// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package postgres

import (
	"archive/zip"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgerrcode"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

var (
	// ErrNoTables is that a database has nothing of a server.
	ErrNoTables = errors.New("the database has no tables of a server yet")
	// ErrChanging is that the tables are neither those of one version nor of the next.
	ErrChanging = errors.New("the tables of the database are being changed for another version, or that has failed")
	// ErrNewerTables is that a newer Wallfacer has changed the tables of a database.
	ErrNewerTables = errors.New("a newer version of Wallfacer uses this database")
	// ErrNotEmpty is that a database has tables of a server already.
	ErrNotEmpty = errors.New("the database already has tables of a server")
	// ErrNoBackup is that a file is not a backup of a server, or not all of it.
	ErrNoBackup = errors.New("the file is not a complete backup of a server")
	// ErrNewerBackup is that this program cannot read a backup, because a newer one has
	// made it.
	ErrNewerBackup = errors.New("a newer version of Wallfacer has made this backup")
)

// backupFormat is the number of the form that a backup has. It grows when an earlier
// program could not read a file correctly. New tables and columns need no new number:
// the version of the tables is in the file, too.
const backupFormat = 1

// backupManifest is the first file in a backup, which says what the others are.
const backupManifest = "wallfacer-server-backup.json"

type manifest struct {
	Format  int         `json:"format"`
	Made    time.Time   `json:"made"`
	Version string      `json:"version"` // of Wallfacer
	Tables  int         `json:"tables"`  // number of the last migration
	Content []tableRows `json:"content"`
}

// tableRows is a table in a backup. Its rows are in a file of its name, in the text format
// of COPY.
type tableRows struct {
	Table   string   `json:"table"`
	Columns []string `json:"columns"`
}

// savedTables are the tables in a backup, each after those that it refers to.
var savedTables = []string{
	"spec_comment_threads", "spec_comments",
	"people", "identities", "sessions",
	"organizations", "memberships", "invitations", "edges",
	"organization_shipping", "organization_rules", "member_spending",
	"boards", "board_repositories", "board_readers", "board_tasks", "board_entries",
	"board_projects", "board_files", "board_notes",
}

// unsavedTables are those that a backup leaves out. The codes in edge_joins are there as
// they are, and open the way for a computer. They work for ten minutes only, so nobody can
// use them after a restore.
var unsavedTables = []string{"edge_joins"}

// Saved is what is in a backup.
type Saved struct {
	Made    time.Time
	Version string // of the Wallfacer that has made it
	Tables  int
	Rows    int64
}

// Save writes all tables of the database at a direct address, as they are at one moment.
// Others can use the database meanwhile. An update of the tables waits until it is done.
// version is that of this program.
func Save(ctx context.Context, url, version string, to io.Writer) (Saved, error) {
	saved := Saved{Made: time.Now(), Version: version}
	err := within(ctx, url, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		about := manifest{Format: backupFormat, Made: saved.Made, Version: version}
		var err error
		if about.Tables, err = holdVersion(ctx, tx); err != nil {
			return err
		}
		if about.Content, err = content(ctx, tx); err != nil {
			return err
		}
		saved.Tables = len(about.Content)
		archive := zip.NewWriter(to)
		out, err := entry(archive, backupManifest, saved.Made)
		if err != nil {
			return err
		}
		if err := json.MarshalWrite(out, about, jsonopt.Write); err != nil {
			return err
		}
		for _, t := range about.Content {
			if out, err = entry(archive, t.Table, saved.Made); err != nil {
				return err
			}
			tag, err := tx.Conn().PgConn().CopyTo(ctx, out, "COPY "+t.sql()+" TO STDOUT")
			if err != nil {
				return fmt.Errorf("read the table %s: %w", t.Table, err)
			}
			saved.Rows += tag.RowsAffected()
		}
		return archive.Close()
	})
	if err != nil {
		return Saved{}, err
	}
	return saved, nil
}

func entry(archive *zip.Writer, name string, at time.Time) (io.Writer, error) {
	return archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: at})
}

// within runs work in one transaction on a connection of its own, in which values are
// written as text in one way, whatever the settings of the database are.
func within(ctx context.Context, url string, how pgx.TxOptions, work func(pgx.Tx) error) error {
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	// Whatever is not committed by then is undone by the database.
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	return pgx.BeginTxFunc(ctx, conn, how, func(tx pgx.Tx) error {
		for _, set := range []string{"client_encoding = 'UTF8'", "datestyle = 'ISO'", "extra_float_digits = 3"} {
			if _, err := tx.Exec(ctx, "SET LOCAL "+set); err != nil {
				return err
			}
		}
		return work(tx)
	})
}

// holdVersion returns the version of the tables, and keeps it as it is until the end of the
// transaction: whoever changes the tables writes the version first. Nothing may be read
// before, because the first thing that is read decides on the moment that all others show.
func holdVersion(ctx context.Context, tx pgx.Tx) (int, error) {
	_, err := tx.Exec(ctx, "LOCK TABLE schema_migrations IN ACCESS SHARE MODE")
	if missing, ok := errors.AsType[*pgconn.PgError](err); ok && missing.Code == pgerrcode.UndefinedTable {
		return 0, ErrNoTables
	}
	if err != nil {
		return 0, fmt.Errorf("hold the version of the tables: %w", err)
	}
	var version int
	var dirty bool
	err = tx.QueryRow(ctx, "SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, ErrNoTables
	case err != nil:
		return 0, fmt.Errorf("read the version of the tables: %w", err)
	case dirty:
		return 0, ErrChanging
	}
	steps, err := migrations()
	if err != nil {
		return 0, err
	}
	if version > latestOf(steps) {
		return 0, ErrNewerTables
	}
	return version, nil
}

// content returns the tables to save. Those of an older version can be fewer.
func content(ctx context.Context, tx pgx.Tx) ([]tableRows, error) {
	var tables []tableRows
	for _, name := range savedTables {
		rows, err := tx.Query(ctx, `
			SELECT attname FROM pg_attribute
			WHERE attrelid = to_regclass($1) AND attnum > 0 AND NOT attisdropped
			ORDER BY attnum`, name)
		if err != nil {
			return nil, err
		}
		columns, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return nil, fmt.Errorf("read the columns of %s: %w", name, err)
		}
		if len(columns) > 0 {
			tables = append(tables, tableRows{Table: name, Columns: columns})
		}
	}
	return tables, nil
}

// sql names the table and its columns for COPY.
func (t tableRows) sql() string {
	columns := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		columns[i] = pgx.Identifier{c}.Sanitize()
	}
	return pgx.Identifier{t.Table}.Sanitize() + " (" + strings.Join(columns, ", ") + ")"
}

// Restore writes a backup into the database at a direct address, which must have no
// tables of a server. All of it is there afterwards, or nothing. The tables are made as
// they were when it was saved, and then brought to the version of this program, as those of
// a server are that is updated.
func Restore(ctx context.Context, url string, file io.ReaderAt, size int64) (Saved, error) {
	steps, err := migrations()
	if err != nil {
		return Saved{}, err
	}
	archive, about, err := readBackup(file, size, latestOf(steps))
	if err != nil {
		return Saved{}, err
	}
	saved := Saved{Made: about.Made, Version: about.Version, Tables: len(about.Content)}
	err = within(ctx, url, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if err := hasNoTables(ctx, tx); err != nil {
			return err
		}
		then, later := steps, []migration(nil)
		if i := slices.IndexFunc(steps, func(m migration) bool { return m.number > about.Tables }); i >= 0 {
			then, later = steps[:i], steps[i:]
		}
		if err := stamp(ctx, tx, latestOf(steps)); err != nil {
			return err
		}
		if err := apply(ctx, tx, then); err != nil {
			return err
		}
		for _, t := range about.Content {
			rows, err := fill(ctx, tx, archive, t)
			if err != nil {
				return fmt.Errorf("write the table %s: %w", t.Table, err)
			}
			saved.Rows += rows
		}
		return apply(ctx, tx, later)
	})
	if err != nil {
		return Saved{}, err
	}
	return saved, nil
}

// readBackup returns what is in a backup, once all of it has been read: a file that was cut
// off or has changed is found before anything is written.
func readBackup(file io.ReaderAt, size int64, latest int) (*zip.Reader, manifest, error) {
	var about manifest
	archive, err := zip.NewReader(file, size)
	if err != nil {
		return nil, about, fmt.Errorf("%w: %w", ErrNoBackup, err)
	}
	text, err := fs.ReadFile(archive, backupManifest)
	if err == nil {
		err = json.Unmarshal(text, &about, jsonopt.Read)
	}
	if err != nil {
		return nil, about, fmt.Errorf("%w: %w", ErrNoBackup, err)
	}
	if about.Format > backupFormat || about.Tables > latest {
		return nil, about, ErrNewerBackup
	}
	for _, t := range about.Content {
		in, err := archive.Open(t.Table)
		if err == nil {
			_, err = io.Copy(io.Discard, in) // it checks the sum at the end
			err = errors.Join(err, in.Close())
		}
		if err != nil {
			return nil, about, fmt.Errorf("%w: %s: %w", ErrNoBackup, t.Table, err)
		}
	}
	return archive, about, nil
}

func hasNoTables(ctx context.Context, tx pgx.Tx) error {
	for _, name := range slices.Concat([]string{"schema_migrations"}, savedTables, unsavedTables) {
		var there bool
		if err := tx.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", name).Scan(&there); err != nil {
			return fmt.Errorf("look for the table %s: %w", name, err)
		}
		if there {
			return fmt.Errorf("%w: %s", ErrNotEmpty, name)
		}
	}
	return nil
}

func fill(ctx context.Context, tx pgx.Tx, archive *zip.Reader, t tableRows) (int64, error) {
	in, err := archive.Open(t.Table)
	if err != nil {
		return 0, err
	}
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, in, "COPY "+t.sql()+" FROM STDIN")
	return tag.RowsAffected(), errors.Join(err, in.Close())
}

// A migration is a step from one version of the tables to the next.
type migration struct {
	number int
	sql    string
}

func latestOf(steps []migration) int { return steps[len(steps)-1].number }

// migrations returns all that are in the program, in their order.
func migrations() ([]migration, error) {
	files, err := iofs.New(migrationsFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("read the migrations: %w", err)
	}
	var steps []migration
	number, err := files.First()
	for ; err == nil; number, err = files.Next(number) {
		in, _, err := files.ReadUp(number)
		if err != nil {
			return nil, fmt.Errorf("read the migration %d: %w", number, err)
		}
		text, err := io.ReadAll(in)
		if err := errors.Join(err, in.Close()); err != nil {
			return nil, fmt.Errorf("read the migration %d: %w", number, err)
		}
		steps = append(steps, migration{int(number), string(text)})
	}
	if !errors.Is(err, fs.ErrNotExist) { // which follows the last one
		return nil, fmt.Errorf("read the migrations: %w", err)
	}
	return steps, nil
}

// apply changes the tables in the transaction. golang-migrate has one for each step, so a
// restore that fails later would leave tables behind.
func apply(ctx context.Context, tx pgx.Tx, steps []migration) error {
	for _, m := range steps {
		if _, err := tx.Conn().PgConn().Exec(ctx, m.sql).ReadAll(); err != nil {
			return fmt.Errorf("make the tables of version %d: %w", m.number, err)
		}
	}
	return nil
}

// stamp writes the version of the tables where golang-migrate looks for it.
func stamp(ctx context.Context, tx pgx.Tx, version int) error {
	if _, err := tx.Exec(ctx, "CREATE TABLE schema_migrations (version bigint NOT NULL PRIMARY KEY, dirty boolean NOT NULL)"); err != nil {
		return fmt.Errorf("write the version of the tables: %w", err)
	}
	if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (version, dirty) VALUES ($1, false)", version); err != nil {
		return fmt.Errorf("write the version of the tables: %w", err)
	}
	return nil
}
