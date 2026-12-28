// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"golang.org/x/text/unicode/norm"
)

// An Organization is people who work together. Somebody who works alone has one
// with one member.
type Organization struct {
	ID string `db:"id"`
	// Slug names it in addresses. It stays when the name changes, so that links
	// go on working.
	Slug    string    `db:"slug"`
	Name    string    `db:"name"`
	Created time.Time `db:"created"`
}

// A Role is what a member may do.
type Role string

// An owner manages the members, the invitations and the name. The others do
// none of that.
const (
	Owner Role = "owner"
	Plain Role = "member"
)

type membership struct {
	ID     string    `db:"id"`
	Org    string    `db:"org"`
	Person string    `db:"person"`
	Role   Role      `db:"role"`
	Since  time.Time `db:"since"`
}

// A Place is an organization as one of its members sees it.
type Place struct {
	Organization
	Role Role
}

// A Member is a person as the others in an organization see them.
type Member struct {
	Person
	Role  Role
	Since time.Time
}

// Organizations lists where a person belongs, by name.
func (d *Directory) Organizations(ctx context.Context, person string) (places []Place, err error) {
	err = d.view(ctx, func(t tx) error {
		mine, err := memberships.Find(ctx, t, "person", person)
		if err != nil {
			return err
		}
		for _, m := range mine {
			o, err := organizations.One(ctx, t, "id", m.Org)
			if err != nil {
				return err
			}
			places = append(places, Place{Organization: o, Role: m.Role})
		}
		return nil
	})
	slices.SortFunc(places, func(a, b Place) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.Slug, b.Slug))
	})
	return places, err
}

// Enter returns an organization and what the person may do there. It reads the
// membership each time, so whoever was removed is out at their next request.
func (d *Directory) Enter(ctx context.Context, person, slug string) (place Place, err error) {
	err = d.view(ctx, func(t tx) (err error) {
		place, err = t.enter(ctx, person, slug)
		return err
	})
	return place, err
}

func (t tx) enter(ctx context.Context, person, slug string) (Place, error) {
	o, err := organizations.One(ctx, t, "slug", slug)
	if err != nil {
		return Place{}, err
	}
	m, err := t.membership(ctx, person, o.ID)
	return Place{Organization: o, Role: m.Role}, err
}

// membership returns the place of a person in an organization by its id.
func (t tx) membership(ctx context.Context, person, org string) (membership, error) {
	mine, err := memberships.Find(ctx, t, "person", person)
	if err != nil {
		return membership{}, err
	}
	i := slices.IndexFunc(mine, func(m membership) bool { return m.Org == org })
	if i < 0 {
		return membership{}, ErrNotFound
	}
	return mine[i], nil
}

// own is enter for what only an owner may do.
func (t tx) own(ctx context.Context, person, slug string) (Organization, error) {
	place, err := t.enter(ctx, person, slug)
	if err == nil && place.Role != Owner {
		err = ErrNotOwner
	}
	return place.Organization, err
}

// Open remembers the organization that a person looks at, so that they come
// back to it. No session begins or ends.
func (d *Directory) Open(ctx context.Context, person, slug string) error {
	return d.change(ctx, func(t tx) error {
		place, err := t.enter(ctx, person, slug)
		if err != nil {
			return err
		}
		return t.open(ctx, person, place.ID)
	})
}

func (t tx) open(ctx context.Context, person, org string) error {
	p, err := people.One(ctx, t, "id", person)
	if err != nil {
		return err
	}
	p.Org = org
	return people.Put(ctx, t, p)
}

// CreateOrganization makes an organization with the person as its owner, and
// opens it. The error is ErrTooManyOrganizations when they own too many.
func (d *Directory) CreateOrganization(ctx context.Context, person, name string) (o Organization, err error) {
	name, err = CleanName(name)
	if err != nil {
		return Organization{}, err
	}
	err = d.change(ctx, func(t tx) error {
		p, err := people.One(ctx, t, "id", person)
		if err != nil {
			return err
		}
		mine, err := memberships.Find(ctx, t, "person", person)
		if err != nil {
			return err
		}
		if len(slices.DeleteFunc(mine, func(m membership) bool { return m.Role != Owner })) >= mostOrganizations {
			return ErrTooManyOrganizations
		}
		o, err = t.newOrganization(ctx, p, name, now())
		return err
	})
	return o, err
}

func (t tx) newOrganization(ctx context.Context, owner Person, name string, now time.Time) (Organization, error) {
	slug, err := t.freeSlug(ctx, name)
	if err != nil {
		return Organization{}, err
	}
	o := Organization{ID: uuid.NewString(), Slug: slug, Name: name, Created: now}
	if err := organizations.Put(ctx, t, o); err != nil {
		return Organization{}, err
	}
	if err := t.join(ctx, o.ID, owner.ID, Owner, now); err != nil {
		return Organization{}, err
	}
	return o, t.open(ctx, owner.ID, o.ID)
}

func (t tx) join(ctx context.Context, org, person string, role Role, now time.Time) error {
	return memberships.Put(ctx, t, membership{ID: uuid.NewString(), Org: org, Person: person, Role: role, Since: now})
}

// RenameOrganization gives an organization another name. Its address stays.
func (d *Directory) RenameOrganization(ctx context.Context, by, slug, name string) error {
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	return d.change(ctx, func(t tx) error {
		o, err := t.own(ctx, by, slug)
		if err != nil {
			return err
		}
		o.Name = name
		return organizations.Put(ctx, t, o)
	})
}

// Members lists the people of an organization, for one of them, by name.
func (d *Directory) Members(ctx context.Context, by, slug string) (list []Member, err error) {
	err = d.view(ctx, func(t tx) error {
		place, err := t.enter(ctx, by, slug)
		if err != nil {
			return err
		}
		all, err := memberships.Find(ctx, t, "org", place.ID)
		if err != nil {
			return err
		}
		for _, m := range all {
			p, err := people.One(ctx, t, "id", m.Person)
			if err != nil {
				return err
			}
			list = append(list, Member{Person: p, Role: m.Role, Since: m.Since})
		}
		return nil
	})
	slices.SortFunc(list, func(a, b Member) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), a.Since.Compare(b.Since))
	})
	return list, err
}

// Within returns the people of an organization by their ids. The caller has asked
// before whether the one who wants to know belongs to it.
func (d *Directory) Within(ctx context.Context, org string) (map[string]Person, error) {
	within := map[string]Person{}
	err := d.view(ctx, func(t tx) error {
		all, err := memberships.Find(ctx, t, "org", org)
		if err != nil {
			return err
		}
		for _, m := range all {
			if within[m.Person], err = people.One(ctx, t, "id", m.Person); err != nil {
				return err
			}
		}
		return nil
	})
	return within, err
}

// People returns those of the people with the ids that are known, by their ids. It is
// for naming who did something in an organization, also when they have left it since.
func (d *Directory) People(ctx context.Context, ids []string) (map[string]Person, error) {
	known := make(map[string]Person, len(ids))
	err := d.view(ctx, func(t tx) error {
		for _, id := range ids {
			p, err := people.One(ctx, t, "id", id)
			if errors.Is(err, ErrNotFound) {
				continue
			}
			if err != nil {
				return err
			}
			known[id] = p
		}
		return nil
	})
	return known, err
}

// SetRole changes what a member may do. An owner can give their own role up
// while there is another one.
func (d *Directory) SetRole(ctx context.Context, by, slug, person string, role Role) error {
	return d.change(ctx, func(t tx) error {
		o, err := t.own(ctx, by, slug)
		if err != nil {
			return err
		}
		m, err := t.membership(ctx, person, o.ID)
		if err != nil {
			return err
		}
		if role != Owner {
			if err := t.keepOwner(ctx, m); err != nil {
				return err
			}
		}
		m.Role = role
		return memberships.Put(ctx, t, m)
	})
}

// RemoveMember takes a person out of an organization, with the edges they joined
// to it and the invitations they made, which would let them back in. A member
// can leave by themselves, and an owner can remove others.
func (d *Directory) RemoveMember(ctx context.Context, by, slug, person string) error {
	return d.change(ctx, func(t tx) error {
		place, err := t.enter(ctx, by, slug)
		if err != nil {
			return err
		}
		if by != person && place.Role != Owner {
			return ErrNotOwner
		}
		m, err := t.membership(ctx, person, place.ID)
		if err != nil {
			return err
		}
		if err := t.keepOwner(ctx, m); err != nil {
			return err
		}
		if err := t.removeEdges(ctx, person, place.ID); err != nil {
			return err
		}
		if err := t.removeInvitations(ctx, person, place.ID); err != nil {
			return err
		}
		if err := t.removeAccounts(ctx, place.ID, func(a account) bool { return a.Person == person }); err != nil {
			return err
		}
		return memberships.Remove(ctx, t, "id", m.ID)
	})
}

// keepOwner refuses to go on without the owner m when there is no other one:
// nobody could manage the organization any more.
func (t tx) keepOwner(ctx context.Context, m membership) error {
	if m.Role != Owner {
		return nil
	}
	all, err := memberships.Find(ctx, t, "org", m.Org)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(all, func(o membership) bool { return o.Role == Owner && o.ID != m.ID }) {
		return ErrLastOwner
	}
	return nil
}

// freeSlug returns the name of an organization in a form for addresses that no
// other one has.
func (t tx) freeSlug(ctx context.Context, name string) (string, error) {
	base := slugOf(name)
	for n := 1; ; n++ {
		slug := base
		if n > 1 {
			slug += "-" + strconv.Itoa(n)
		}
		// An edge calls its own organization local.
		if slug == "local" {
			continue
		}
		if _, err := organizations.One(ctx, t, "slug", slug); errors.Is(err, ErrNotFound) {
			return slug, nil
		} else if err != nil {
			return "", err
		}
	}
}

// slugOf writes a name in small letters, digits and hyphens: "Müller & Söhne"
// is muller-sohne. A name in another script is team.
func slugOf(name string) string {
	var b strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(name)) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r): // the dots of ü, which stand alone now
		case !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	slug := b.String()
	return cmp.Or(strings.Trim(slug[:min(len(slug), 40)], "-"), "team")
}
