// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package directory knows the people of a server, how each of them signs in,
// and which organizations they belong to.
//
// It holds the rules and not only the records: who may do something is given to
// each method, and a method that a person may not call changes nothing. What is
// about an organization is refused with [ErrNotFound] to somebody outside, so
// that nobody learns which organizations there are.
//
// Whatever opens something is a secret that is shown once: the session of a
// browser, the link of an invitation, the token of an edge. Only its hash is
// kept, so a copy of the database opens nothing.
package directory

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/signin"
)

// A Directory is safe for use by several requests at once.
type Directory struct{ store tables.Store }

// New returns the directory that is kept in store.
func New(store tables.Store) *Directory { return &Directory{store} }

// The reasons to refuse something. A caller tells them apart to say what the
// person can do about it.
var (
	ErrNotFound       = tables.ErrNotFound
	ErrNotOwner       = errors.New("only an owner of the organization may do this")
	ErrLastOwner      = errors.New("the organization would have no owner")
	ErrIdentityTaken  = errors.New("the identity belongs to another person")
	ErrLastIdentity   = errors.New("the person could not sign in any more")
	ErrName           = errors.New("the name is empty or too long")
	ErrNotConfirmed   = errors.New("nobody has confirmed the code yet")
	ErrTooManyWaiting = errors.New("too many edges wait for a confirmation")

	ErrTooManyOrganizations = errors.New("the person owns too many organizations")
	ErrTooManyInvitations   = errors.New("too many invitations of the organization are open")
)

// What one account can fill the database with. Each organization can have boards and files of
// its own.
const (
	mostOrganizations = 50  // that one person owns
	mostInvitations   = 200 // of one organization that can still be used
)

// A Person is somebody who signed in here at least once.
type Person struct {
	ID      string    `db:"id"`
	Name    string    `db:"name"`
	Email   string    `db:"email"`   // what a service said last, for reading only
	Picture string    `db:"picture"` // likewise
	Org     string    `db:"org"`     // id of the organization they had open last
	Created time.Time `db:"created"`
}

// An Identity is one way in which a person signs in.
type Identity struct {
	ID      string    `db:"id"`
	Person  string    `db:"person"`
	Service string    `db:"service"` // signin.Service.ID
	Issuer  string    `db:"issuer"`
	Subject string    `db:"subject"`
	Name    string    `db:"name"`
	Email   string    `db:"email"`
	Added   time.Time `db:"added"`
}

// A session is a browser in which somebody is signed in.
type session struct {
	ID     string    `db:"id"` // hash of the secret in the cookie
	Person string    `db:"person"`
	Ends   time.Time `db:"ends"`
}

// SessionLife is how long a browser stays signed in after it was last used.
const SessionLife = 30 * 24 * time.Hour

// SignIn signs in the person that a service named, and returns the secret of
// the new session. Whoever is not known yet becomes a person of their own with
// an organization of their own. An address of mail that is known already
// changes nothing about that: a service that does not check addresses could
// otherwise let one person into the account of another.
func (d *Directory) SignIn(ctx context.Context, service string, who signin.Identity) (secret string, err error) {
	secret = rand.Text()
	err = d.change(ctx, func(t tx) error {
		now := now()
		person, err := t.signedIn(ctx, service, who, now)
		if err != nil {
			return err
		}
		if err := sessions.RemoveOld(ctx, t, now); err != nil {
			return err
		}
		return sessions.Put(ctx, t, session{ID: hash(secret), Person: person, Ends: now.Add(SessionLife)})
	})
	return secret, err
}

// signedIn returns the id of the person behind an identity, whom it creates at
// the first time.
func (t tx) signedIn(ctx context.Context, service string, who signin.Identity, now time.Time) (string, error) {
	known, err := t.identity(ctx, who)
	if errors.Is(err, ErrNotFound) {
		return t.newPerson(ctx, service, who, now)
	}
	if err != nil {
		return "", err
	}
	person, err := people.One(ctx, t, "id", known.Person)
	if err != nil {
		return "", err
	}
	known.Service, known.Name, known.Email = service, who.Name, who.Email
	person.Email, person.Picture = cmp.Or(who.Email, person.Email), cmp.Or(who.Picture, person.Picture)
	if err := identities.Put(ctx, t, known); err != nil {
		return "", err
	}
	return person.ID, people.Put(ctx, t, person)
}

func (t tx) newPerson(ctx context.Context, service string, who signin.Identity, now time.Time) (string, error) {
	mailbox, _, _ := strings.Cut(who.Email, "@")
	name, err := CleanName(cmp.Or(who.Name, mailbox))
	if err != nil {
		name = "Unnamed"
	}
	person := Person{ID: uuid.NewString(), Name: name, Email: who.Email, Picture: who.Picture, Created: now}
	if err := people.Put(ctx, t, person); err != nil {
		return "", err
	}
	if err := identities.Put(ctx, t, newIdentity(person.ID, service, who, now)); err != nil {
		return "", err
	}
	_, err = t.newOrganization(ctx, person, name, now)
	return person.ID, err
}

func newIdentity(person, service string, who signin.Identity, now time.Time) Identity {
	return Identity{
		ID: uuid.NewString(), Person: person, Service: service, Issuer: who.Issuer, Subject: who.Subject,
		Name: who.Name, Email: who.Email, Added: now,
	}
}

// identity finds who signs in as somebody at a service.
func (t tx) identity(ctx context.Context, who signin.Identity) (Identity, error) {
	found, err := identities.Find(ctx, t, "subject", who.Subject)
	if err != nil {
		return Identity{}, err
	}
	i := slices.IndexFunc(found, func(i Identity) bool { return i.Issuer == who.Issuer })
	if i < 0 {
		return Identity{}, ErrNotFound
	}
	return found[i], nil
}

// Session returns who is signed in with a secret, and keeps them signed in. The
// error is ErrNotFound when nobody is.
func (d *Directory) Session(ctx context.Context, secret string) (Person, error) {
	var s session
	var person Person
	err := d.view(ctx, func(t tx) (err error) {
		if s, err = sessions.One(ctx, t, "id", hash(secret)); err != nil {
			return err
		}
		if !now().Before(s.Ends) {
			return ErrNotFound
		}
		person, err = people.One(ctx, t, "id", s.Person)
		return err
	})
	if err != nil {
		return Person{}, err
	}
	// Once a day is enough, and saves a write for each request.
	if ends := now().Add(SessionLife); ends.Sub(s.Ends) > 24*time.Hour {
		err = d.change(ctx, func(t tx) error {
			// It can have been ended meanwhile, and must not come back.
			again, err := sessions.One(ctx, t, "id", s.ID)
			if err != nil {
				return err
			}
			again.Ends = ends
			return sessions.Put(ctx, t, again)
		})
	}
	return person, err
}

// SignOut ends one session.
func (d *Directory) SignOut(ctx context.Context, secret string) error {
	return d.change(ctx, func(t tx) error { return sessions.Remove(ctx, t, "id", hash(secret)) })
}

// SignOutEverywhere ends every session of a person.
func (d *Directory) SignOutEverywhere(ctx context.Context, person string) error {
	return d.change(ctx, func(t tx) error { return sessions.Remove(ctx, t, "person", person) })
}

// Rename gives a person another name here. What the services call them does not
// change it.
func (d *Directory) Rename(ctx context.Context, person, name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	return d.change(ctx, func(t tx) error {
		p, err := people.One(ctx, t, "id", person)
		if err != nil {
			return err
		}
		p.Name = name
		return people.Put(ctx, t, p)
	})
}

// Identities lists the ways in which a person signs in, the first one first.
func (d *Directory) Identities(ctx context.Context, person string) (list []Identity, err error) {
	err = d.view(ctx, func(t tx) (err error) {
		list, err = identities.Find(ctx, t, "person", person)
		return err
	})
	slices.SortFunc(list, func(a, b Identity) int { return a.Added.Compare(b.Added) })
	return list, err
}

// AddIdentity gives a person another way to sign in. One that belongs to
// somebody else stays with them.
func (d *Directory) AddIdentity(ctx context.Context, person, service string, who signin.Identity) error {
	return d.change(ctx, func(t tx) error {
		known, err := t.identity(ctx, who)
		if errors.Is(err, ErrNotFound) {
			return identities.Put(ctx, t, newIdentity(person, service, who, now()))
		}
		if err == nil && known.Person != person {
			return ErrIdentityTaken
		}
		return err
	})
}

// RemoveIdentity takes a way to sign in from a person, who keeps at least one.
func (d *Directory) RemoveIdentity(ctx context.Context, person, id string) error {
	return d.change(ctx, func(t tx) error {
		list, err := identities.Find(ctx, t, "person", person)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(list, func(i Identity) bool { return i.ID == id }) {
			return ErrNotFound
		}
		if len(list) == 1 {
			return ErrLastIdentity
		}
		return identities.Remove(ctx, t, "id", id)
	})
}

// hash is what is kept of a secret. The secrets are random and long, so they
// cannot be guessed from it.
func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func now() time.Time { return time.Now().UTC().Truncate(time.Second) }

// longestName is how long the name of a person or an organization can be.
const longestName = 80

// CleanName returns a name in one line without spaces around it, or ErrName.
func CleanName(name string) (string, error) {
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if name == "" || len([]rune(name)) > longestName {
		return "", ErrName
	}
	return name, nil
}
