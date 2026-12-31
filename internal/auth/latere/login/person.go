// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package login

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"latere.ai/x/pkg/authkit/oidc"
)

const (
	// askAfter is how long the answer about a person is good for. An organization that they enter
	// is there after that.
	askAfter = 5 * time.Minute
	// tryAfter is the same after the service did not tell everything.
	tryAfter = 30 * time.Second
	// tellingTakes is how long the service has to tell about them.
	tellingTakes = 10 * time.Second
)

// A Person is who is signed in, as the service describes them.
type Person struct {
	Sub       string // names them for good
	Email     string
	Name      string // empty when it is not known
	AvatarURL string // empty when there is no picture
	Initials  string
	// Organizations are those that the person is in, and nil while they are not known.
	Organizations []Organization
}

// An Organization is one at the service.
type Organization struct {
	ID    string
	Name  string
	Owner bool // the person is one of its owners
}

// known is what the service has told last.
type known struct {
	mu     sync.Mutex // one request at a time
	person *Person
	until  time.Time
	fault  error
}

// Person returns who is signed in. With an error beside a person, the service did not tell
// everything, and what it had told before is there.
func (k *Keeper) Person(ctx context.Context) (*Person, error) {
	who := k.Who()
	if who == "" {
		_, err := k.usable()
		return nil, cmp.Or(err, ErrNameless)
	}
	k.known.mu.Lock()
	defer k.known.mu.Unlock()
	was := k.known.person
	if was != nil && was.Sub != who {
		was = nil
	}
	if was != nil && time.Now().Before(k.known.until) {
		return was, k.known.fault
	}
	is, err := k.askWho(ctx, who)
	switch {
	case errors.Is(err, ErrEnded), errors.Is(err, ErrNone): // the service has said so just now
		return nil, err
	case ctx.Err() != nil:
		return is, err // nobody has waited for the answer, which says nothing about the service
	}
	if err != nil && was != nil {
		is = was
	}
	k.known.person, k.known.fault, k.known.until = is, err, time.Now().Add(askAfter)
	if err != nil {
		k.known.until = time.Now().Add(tryAfter)
	}
	return is, err
}

// askWho asks the service about a person. It returns at least their ID.
func (k *Keeper) askWho(ctx context.Context, who string) (*Person, error) {
	person := &Person{Sub: who, Initials: oidc.Initials("", "")}
	token, err := k.Token(ctx)
	if err != nil {
		return person, err
	}
	ctx, stop := context.WithTimeout(ctx, tellingTakes)
	defer stop()
	me, err := k.client.BuildMeFromToken(ctx, token)
	if me == nil {
		return person, err
	}
	person = &Person{Sub: me.Sub, Email: me.Email, Name: me.Name, AvatarURL: me.AvatarURL, Initials: me.Initials}
	for _, o := range me.Orgs {
		person.Organizations = append(person.Organizations, Organization{ID: o.ID, Name: o.Name, Owner: o.Owner})
	}
	if me.Orgs != nil && person.Organizations == nil {
		person.Organizations = []Organization{} // the person is in none, and that is known
	}
	if err != nil {
		return person, fmt.Errorf("ask Latere who is signed in: %w", err)
	}
	return person, nil
}
