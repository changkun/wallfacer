// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package postgres

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/jackc/pgx/v5"
	"latere.ai/x/pkg/wait"
)

// ErrAnother is that another process at the database serves, or is about to.
var ErrAnother = errors.New("another process serves")

const (
	// askEvery is how often a process looks whether it is its turn, and whether it still is.
	// Between two processes, nobody serves for up to twice that long.
	askEvery = time.Second
	// askWithin is how long the database has to answer. A process that hears nothing stops
	// long before another one can have the turn, see silentFor.
	askWithin = 5 * time.Second
	// silentFor has the database end a connection, and free its locks, when nothing has come
	// over it for a while: the computer at its other end is gone, or its process hangs. A
	// PostgreSQL before 14 does not know the setting, and finds out much later.
	silentFor = "SELECT set_config(name, '20s', false) FROM pg_settings WHERE name = 'idle_session_timeout'"
)

// Turns has one of the processes at a database serve, while the others stand by.
//
// Whoever serves holds a lock of the database. It belongs to a connection, so it is free as
// soon as the process ends, however that happens. The connection goes to the direct
// address and is used for nothing else: a pooler would give it to somebody else in between.
//
// A process that has started asks the one that serves to stand by. It shows this with a
// second lock, on a number that is higher than those of all that asked before it. The one
// with the highest number serves next. Whoever has served once asks no more, so that two
// processes do not take the turn from each other for ever: one whose connection was lost
// comes back and waits.
//
// It is for one goroutine.
type Turns struct {
	url    string
	served bool
	number int64     // among those that ask, 0 until the database was there once
	conn   *pgx.Conn // nil while there is none
	locks  int32     // the first number of the locks. The second is 0 for that of who serves
}

// NewTurns returns the turns at the database with a direct address.
func NewTurns(url string) *Turns { return &Turns{url: url} }

// Take returns once it is the turn of this process, or fails when ctx ends. Until then it
// tells standsBy again and again why it is not: with [ErrAnother], or with what is wrong
// with the database.
func (t *Turns) Take(ctx context.Context, standsBy func(why error)) error {
	for {
		mine, err := t.ask(ctx)
		if mine {
			return nil
		}
		if err != nil {
			t.hangUp(ctx)
		} else {
			err = ErrAnother
		}
		if ctx.Err() == nil {
			standsBy(err)
		}
		if err := wait.Sleep(ctx, askEvery); err != nil {
			t.hangUp(ctx)
			return err
		}
	}
}

// Keep returns when the process has to give the turn back, and says why: with [ErrAnother]
// when a newer one asks for it, with the error of ctx when that ends, or with why the
// connection is lost, and the lock with it.
func (t *Turns) Keep(ctx context.Context) error {
	for {
		if err := t.listen(ctx, askEvery); err != nil {
			return err
		}
		asked, cancel := context.WithTimeout(ctx, askWithin)
		newest, err := t.newest(asked)
		cancel()
		if err != nil {
			return errors.Join(ctx.Err(), err)
		}
		if newest > t.number {
			return ErrAnother
		}
	}
}

// listen waits for a time, or fails as soon as the connection is lost: another process can
// have the turn from then on. Nothing is said over the connection meanwhile.
func (t *Turns) listen(ctx context.Context, d time.Duration) error {
	silence, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	_, err := t.conn.WaitForNotification(silence)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && silence.Err() == nil {
		return fmt.Errorf("the connection to the database is lost: %w", err)
	}
	return nil
}

// GiveBack lets another process serve, also when ctx has ended. This one can take the turn
// again.
func (t *Turns) GiveBack(ctx context.Context) {
	t.served = true
	t.hangUp(ctx)
}

// ask takes the turn if nobody has it and nobody who is newer waits for it.
func (t *Turns) ask(ctx context.Context) (mine bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, askWithin)
	defer cancel()
	if t.conn == nil {
		if err := t.connect(ctx); err != nil {
			return false, err
		}
	}
	newest, err := t.newest(ctx)
	if err != nil || newest > t.number {
		return false, err
	}
	if err := t.conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1, 0)", t.locks).Scan(&mine); err != nil {
		return false, fmt.Errorf("ask the database for the turn: %w", err)
	}
	return mine, nil
}

// connect opens the connection, and shows there that this process is new if it is.
func (t *Turns) connect(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, t.url)
	if err != nil {
		return err
	}
	t.conn = conn // from here on, the caller closes it
	var schema string
	var now time.Time
	if err := conn.QueryRow(ctx, "SELECT coalesce(current_schema(), ''), clock_timestamp()").Scan(&schema, &now); err != nil {
		return fmt.Errorf("read the time of the database: %w", err)
	}
	if _, err := conn.Exec(ctx, silentFor); err != nil {
		return fmt.Errorf("set how long the database waits: %w", err)
	}
	// Two servers can have their tables in two schemas of one database.
	name := fnv.New32a()
	_, _ = name.Write([]byte("wallfacer web " + schema)) // a hash takes everything
	t.locks = int32(name.Sum32() >> 1)                   //nolint:gosec // it has 31 bits
	if t.served {
		return nil
	}
	if t.number == 0 {
		newest, err := t.newest(ctx)
		if err != nil {
			return err
		}
		// The time is higher than all numbers from before that nobody shows any more.
		t.number = max(now.Unix()-epoch, newest+1)
	}
	// Two that start at one moment can show the same number. Then the one that is faster
	// serves.
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock_shared($1, $2)", t.locks, int32(t.number)); err != nil { //nolint:gosec // it fits until 2093
		return fmt.Errorf("ask for the turn: %w", err)
	}
	return nil
}

// epoch is the beginning of 2025. The number of a lock has 32 bits.
const epoch = 1735689600

// newest returns the highest number that a process shows, or 0. It fails when the
// connection is lost.
func (t *Turns) newest(ctx context.Context) (number int64, err error) {
	err = t.conn.QueryRow(ctx, `
		SELECT coalesce(max(objid::bigint), 0) FROM pg_locks
		WHERE locktype = 'advisory' AND objsubid = 2 AND classid::bigint = $1
			AND database = (SELECT oid FROM pg_database WHERE datname = current_database())`, int64(t.locks)).Scan(&number)
	if err != nil {
		return 0, fmt.Errorf("ask the database who serves: %w", err)
	}
	return number, nil
}

// hangUp ends the connection. The locks are free then, also when the database cannot be
// told.
func (t *Turns) hangUp(ctx context.Context) {
	if t.conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer cancel()
	_ = t.conn.Close(ctx) // it is of no use any more, in any case
	t.conn = nil
}
