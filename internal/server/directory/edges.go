// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"context"
	"crypto/rand"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// JoinLife is how long an edge waits for a person to confirm its code.
const JoinLife = 10 * time.Minute

// mostJoins is how many edges can wait at once. Whoever asks is not known yet,
// so this keeps a stranger from filling the database.
const mostJoins = 1000

// An Edge is a computer that somebody joined to an organization. It acts for
// that person there.
type Edge struct {
	ID      string
	Name    string // of the computer
	Person  Person
	Org     Organization
	Created time.Time
	Seen    time.Time // when it last connected, to the hour
	Holds   int64     // the number of the rules that it has, see [Directory.Report]
	Version string    // of its Wallfacer, empty until it has asked for the rules
}

type edge struct {
	ID      string    `db:"id"`
	Secret  string    `db:"secret"` // hash of its token
	Person  string    `db:"person"`
	Org     string    `db:"org"`
	Name    string    `db:"name"`
	Created time.Time `db:"created"`
	Seen    time.Time `db:"seen"`
	Holds   int64     `db:"rules_number"`
	Version string    `db:"version"`
}

// A join is an edge that waits. Person and Org are empty until somebody
// confirms it.
type join struct {
	ID     string    `db:"id"` // hash of the secret that only the edge has
	Code   string    `db:"code"`
	Name   string    `db:"name"`
	Person string    `db:"person"`
	Org    string    `db:"org"`
	Ends   time.Time `db:"ends"`
}

// AskToJoin starts to join a computer. The code is for the person, who confirms
// it in a browser where they are signed in, and the secret is for the edge to
// fetch its token with.
func (d *Directory) AskToJoin(ctx context.Context, name string) (code, secret string, err error) {
	name, err = CleanName(name)
	if err != nil {
		return "", "", err
	}
	code, secret = newCode(), rand.Text()
	err = d.change(ctx, func(t tx) error {
		now := now()
		if err := joins.RemoveOld(ctx, t, now); err != nil {
			return err
		}
		waiting, err := joins.Count(ctx, t)
		if err != nil {
			return err
		}
		if waiting >= mostJoins {
			return ErrTooManyWaiting
		}
		return joins.Put(ctx, t, join{ID: hash(secret), Code: code, Name: name, Ends: now.Add(JoinLife)})
	})
	return code, secret, err
}

// Waiting returns the name of the computer that waits with a code.
func (d *Directory) Waiting(ctx context.Context, code string) (name string, err error) {
	err = d.view(ctx, func(t tx) error {
		j, err := t.waiting(ctx, code)
		name = j.Name
		return err
	})
	return name, err
}

// Confirm joins the computer that waits with a code to an organization, for the
// person who confirms it.
func (d *Directory) Confirm(ctx context.Context, person, slug, code string) error {
	return d.change(ctx, func(t tx) error {
		place, err := t.enter(ctx, person, slug)
		if err != nil {
			return err
		}
		j, err := t.waiting(ctx, code)
		if err != nil {
			return err
		}
		j.Person, j.Org = person, place.ID
		return joins.Put(ctx, t, j)
	})
}

// waiting finds a code that nobody has confirmed yet.
func (t tx) waiting(ctx context.Context, code string) (join, error) {
	j, err := joins.One(ctx, t, "code", cleanCode(code))
	if err == nil && (j.Person != "" || !now().Before(j.Ends)) {
		err = ErrNotFound
	}
	return j, err
}

// FetchToken gives an edge the token that it goes by from now on, and says who it
// is. It does so once. The error is ErrNotConfirmed while nobody has confirmed the code, and
// ErrNotFound when it has run out.
func (d *Directory) FetchToken(ctx context.Context, secret string) (token string, joined Edge, err error) {
	token = rand.Text()
	err = d.change(ctx, func(t tx) error {
		j, err := joins.One(ctx, t, "id", hash(secret))
		if err != nil {
			return err
		}
		now := now()
		if !now.Before(j.Ends) {
			return ErrNotFound
		}
		if j.Person == "" {
			return ErrNotConfirmed
		}
		if err := joins.Remove(ctx, t, "id", j.ID); err != nil {
			return err
		}
		e := edge{ID: uuid.NewString(), Secret: hash(token), Person: j.Person, Org: j.Org, Name: j.Name, Created: now, Seen: now}
		if err := edges.Put(ctx, t, e); err != nil {
			return err
		}
		joined, err = t.describeEdge(ctx, e)
		return err
	})
	return token, joined, err
}

// Edge returns the edge that goes by a token. It is ErrNotFound once the edge
// was removed, or its person is no longer in the organization.
func (d *Directory) Edge(ctx context.Context, token string) (found Edge, err error) {
	var e edge
	err = d.view(ctx, func(t tx) (err error) {
		if e, err = edges.One(ctx, t, "secret", hash(token)); err != nil {
			return err
		}
		if _, err = t.membership(ctx, e.Person, e.Org); err != nil {
			return err
		}
		found, err = t.describeEdge(ctx, e)
		return err
	})
	if err != nil || now().Sub(e.Seen) < time.Hour {
		return found, err
	}
	err = d.change(ctx, func(t tx) error {
		// It can have been removed meanwhile, and must not come back.
		again, err := edges.One(ctx, t, "id", e.ID)
		if err != nil {
			return err
		}
		again.Seen = now()
		return edges.Put(ctx, t, again)
	})
	return found, err
}

// Edges lists the computers that a person has joined, the newest first.
func (d *Directory) Edges(ctx context.Context, person string) (list []Edge, err error) {
	err = d.view(ctx, func(t tx) error {
		all, err := edges.Find(ctx, t, "person", person)
		if err != nil {
			return err
		}
		for _, e := range all {
			described, err := t.describeEdge(ctx, e)
			if err != nil {
				return err
			}
			list = append(list, described)
		}
		return nil
	})
	slices.SortFunc(list, func(a, b Edge) int { return b.Created.Compare(a.Created) })
	return list, err
}

// RemoveEdge takes a computer of a person away. Its token opens nothing any
// more.
func (d *Directory) RemoveEdge(ctx context.Context, person, id string) error {
	return d.change(ctx, func(t tx) error {
		e, err := edges.One(ctx, t, "id", id)
		if err != nil {
			return err
		}
		if e.Person != person {
			return ErrNotFound
		}
		return edges.Remove(ctx, t, "id", id)
	})
}

// removeEdges takes away what a person joined to an organization, also what
// waits to be fetched.
func (t tx) removeEdges(ctx context.Context, person, org string) error {
	mine, err := edges.Find(ctx, t, "person", person)
	if err != nil {
		return err
	}
	for _, e := range mine {
		if e.Org != org {
			continue
		}
		if err := edges.Remove(ctx, t, "id", e.ID); err != nil {
			return err
		}
	}
	confirmed, err := joins.Find(ctx, t, "person", person)
	if err != nil {
		return err
	}
	for _, j := range confirmed {
		if j.Org != org {
			continue
		}
		if err := joins.Remove(ctx, t, "id", j.ID); err != nil {
			return err
		}
	}
	return nil
}

func (t tx) describeEdge(ctx context.Context, e edge) (Edge, error) {
	person, err := people.One(ctx, t, "id", e.Person)
	if err != nil {
		return Edge{}, err
	}
	org, err := organizations.One(ctx, t, "id", e.Org)
	if err != nil {
		return Edge{}, err
	}
	return Edge{ID: e.ID, Name: e.Name, Person: person, Org: org, Created: e.Created, Seen: e.Seen, Holds: e.Holds, Version: e.Version}, nil
}

// codeLetters are those that cannot be taken for a digit or for each other, and
// that spell no words (RFC 8628, section 6.1).
const codeLetters = "BCDFGHJKLMNPQRSTVWXZ"

// newCode returns a code that a person can read out and type: WDJB-MJHT.
func newCode() string {
	code := make([]byte, 0, 9)
	for len(code) < 9 {
		if len(code) == 4 {
			code = append(code, '-')
		}
		var b [1]byte
		_, _ = rand.Read(b[:]) // it never fails
		// Each letter is as likely as the others: 240 is a multiple of 20.
		if b[0] < 240 {
			code = append(code, codeLetters[b[0]%20])
		}
	}
	return string(code)
}

// cleanCode returns a code as newCode wrote it, however it was typed.
func cleanCode(typed string) string {
	letters := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToUpper(r)
		}
		return -1
	}, typed)
	if len(letters) != 8 {
		return ""
	}
	return letters[:4] + "-" + letters[4:]
}
