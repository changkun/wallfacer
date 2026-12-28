// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package client

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// A Membership is an organization at a server that this computer has joined, and whom it
// acts for there. The token is kept apart from it.
type Membership struct {
	Server Server `json:"server"`
	joining.Account
	// Secret is the name of the [envconfig.Secret] with the token.
	Secret string `json:"secret"`
}

// Key names the organization in what belongs to it here, such as its workspaces: a server
// can have several, and two servers can have one of the same name. A server that does not say
// its ID yet has the computer in its place, which is another one after each joining.
func (m Membership) Key() string {
	return string(m.Server) + "/" + cmp.Or(m.OrganizationID, m.ID)
}

// isSame reports whether two are of one organization. Where an older server says no ID, its
// name has to do.
func (m Membership) isSame(o Membership) bool {
	if m.OrganizationID == "" || o.OrganizationID == "" {
		return m.Server == o.Server && m.Organization == o.Organization
	}
	return m.Server == o.Server && m.OrganizationID == o.OrganizationID
}

// firstSecret has the token in what version 0.8 has kept, which knew one server.
const firstSecret = "server"

// Kept is where this computer keeps the organizations that it has joined: beside the
// settings, for all that run with them.
//
// A token is a secret like the others there. What it belongs to stands in a file of its own,
// so that a running wallfacer can look for a change every other second, and opens the keyring
// of the system only after one.
type Kept struct{ envFile string }

// In returns where a wallfacer whose settings are in envFile keeps them.
func In(envFile string) Kept { return Kept{envFile} }

func (k Kept) path() string { return filepath.Join(filepath.Dir(k.envFile), "server.json") }

func (k Kept) secret(m Membership) envconfig.Secret {
	return envconfig.Secret{EnvFile: k.envFile, Name: m.Secret}
}

// Memberships returns the organizations that this computer has joined, the one that it joined
// first at the beginning.
func (k Kept) Memberships() ([]Membership, error) {
	text, err := wholefile.Read(k.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	var all []Membership
	if err == nil && bytes.HasPrefix(bytes.TrimSpace(text), []byte("{")) {
		one := Membership{Secret: firstSecret}
		err = json.Unmarshal(text, &one, jsonopt.Read)
		all = []Membership{one}
	} else if err == nil {
		err = json.Unmarshal(text, &all, jsonopt.Read)
	}
	if err != nil {
		return nil, fmt.Errorf("read which organizations this computer has joined: %w", err)
	}
	return all, nil
}

// Token returns what this computer shows to the server of an organization.
func (k Kept) Token(m Membership) (string, error) {
	token, err := k.secret(m).Load()
	if err != nil {
		return "", fmt.Errorf("read the token for %s: %w", m.Server, err)
	}
	return token, nil
}

// Untold says that something is done here, and that the server does not know it.
type Untold struct {
	Server Server
	Err    error
}

func (u *Untold) Error() string { return fmt.Sprintf("%s could not be told: %v", u.Server, u.Err) }

func (u *Untold) Unwrap() error { return u.Err }

// Finish waits until a person has confirmed an offer of a server, and keeps what the server
// gives this computer then, as Save does.
func (k Kept) Finish(ctx context.Context, server Server, offer joining.Offer) (Membership, error) {
	grant, err := server.Await(ctx, offer)
	if err != nil {
		return Membership{}, err
	}
	if err := ctx.Err(); err != nil { // the person gave up while the answer was on its way
		return Membership{}, errors.Join(err, leave(context.WithoutCancel(ctx), server, grant.Token))
	}
	m, err := k.Save(ctx, Membership{Server: server, Account: grant.Account}, grant.Token)
	if m.Secret == "" {
		return Membership{}, errors.Join(err, leave(ctx, server, grant.Token)) // nobody could use the token any more
	}
	return m, err
}

// Save keeps an organization behind the others, and returns it as it is kept. When this
// computer was in it already, that ends, and the new one has its place. With an error that is
// an [Untold] it is kept all the same.
//
// The token comes first: once the file has changed, a running wallfacer takes both.
func (k Kept) Save(ctx context.Context, m Membership, token string) (Membership, error) {
	if err := os.MkdirAll(filepath.Dir(k.path()), 0o755); err != nil {
		return Membership{}, fmt.Errorf("keep an organization: %w", err)
	}
	m.Secret = firstSecret + "-" + uuid.NewString() // and not what the server says, because it names a file
	if err := k.secret(m).Save(token); err != nil {
		return Membership{}, fmt.Errorf("keep the token of an organization: %w", err)
	}
	var before *Membership
	err := k.change(func(all []Membership) []Membership {
		i := slices.IndexFunc(all, m.isSame)
		if i < 0 {
			return append(all, m)
		}
		before = new(all[i])
		all[i] = m
		return all
	})
	if err != nil {
		return Membership{}, errors.Join(err, k.secret(m).Delete())
	}
	if before == nil {
		return m, nil
	}
	return m, k.end(ctx, *before)
}

// changing keeps two parts of this program from changing the file at the same moment.
var changing sync.Mutex

// change replaces the organizations by what how makes of them.
func (k Kept) change(how func([]Membership) []Membership) error {
	changing.Lock()
	defer changing.Unlock()
	all, err := k.Memberships()
	if err != nil {
		return err
	}
	if all = how(all); len(all) > 0 {
		err = wholefile.WriteJSON(k.path(), all, 0o600)
	} else if err = os.Remove(k.path()); errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	if err != nil {
		return fmt.Errorf("keep the organizations: %w", err)
	}
	return nil
}

// end deletes the token of an organization that is in the file no more, and tells the server.
func (k Kept) end(ctx context.Context, m Membership) error {
	token, unread := k.Token(m)
	if err := k.secret(m).Delete(); err != nil {
		return fmt.Errorf("forget the token for %s: %w", m.Server, err)
	}
	if unread != nil {
		return &Untold{m.Server, unread}
	}
	return leave(ctx, m.Server, token)
}

func leave(ctx context.Context, server Server, token string) error {
	if err := server.Leave(ctx, token); err != nil {
		return &Untold{server, err}
	}
	return nil
}

// Leave has this computer leave an organization, and tells its server. It is no error when it
// has left already. With an error that is an [Untold] it has left all the same.
func (k Kept) Leave(ctx context.Context, m Membership) error {
	was := false
	err := k.change(func(all []Membership) []Membership {
		return slices.DeleteFunc(all, func(o Membership) bool {
			is := o.Secret == m.Secret
			was = was || is
			return is
		})
	})
	if err != nil || !was {
		return err
	}
	return k.end(ctx, m)
}

// Forget deletes a file that cannot be read, which would be in the way of the next
// organization.
func (k Kept) Forget() error {
	if err := os.Remove(k.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("forget the organizations: %w", err)
	}
	return nil
}
