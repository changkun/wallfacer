// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"unicode"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/pkg/loopback"
)

// A joiner connects this computer to a server of the person's own, and tells
// them on out what happens.
type joiner struct {
	kept client.Kept
	out  io.Writer
	// open shows a page in the browser of the person. It is nil when they do that
	// themselves.
	open func(ctx context.Context, address string) error
}

// join connects this computer, under a name, to the server at an address. A
// person who is signed in there confirms it in a browser. The server that the
// computer was connected to before is told that it has left.
func (j joiner) join(ctx context.Context, address, name string) error {
	address, err := joining.ServerAddress(address)
	if err != nil {
		return err
	}
	before, joined, err := j.kept.Membership()
	if err != nil {
		return err
	}
	var oldToken string
	if joined {
		if oldToken, err = j.kept.Token(); err != nil {
			return err
		}
	}
	server := client.Server(address)
	grant, err := j.confirm(ctx, server, name)
	if errors.Is(err, client.ErrNoSignIn) {
		return fmt.Errorf("%s: %w; whoever runs it turns one on with WALLFACER_SIGNIN and WALLFACER_URL", server, err)
	}
	if err != nil {
		return err
	}
	if err := j.kept.Save(client.Membership{Server: server, Account: grant.Account}, grant.Token); err != nil {
		j.leave(ctx, server, grant.Token) // nobody could use the token any more
		return err
	}
	if joined {
		j.leave(ctx, before.Server, oldToken)
	}
	_, _ = fmt.Fprintln(j.out, describe(client.Membership{Server: server, Account: grant.Account}))
	return nil
}

// confirm has a person confirm this computer, and returns what the server gave.
func (j joiner) confirm(ctx context.Context, server client.Server, name string) (joining.Grant, error) {
	if exposed(string(server)) {
		_, _ = fmt.Fprintf(j.out, "Warning: %s does not begin with https://, so others on the network can read what goes there.\n", server)
	}
	offer, err := server.Ask(ctx, name)
	if err != nil {
		return joining.Grant{}, err
	}
	_, _ = fmt.Fprintf(j.out, "To connect this computer as %q, open this page and check that it shows the code %s:\n\n  %s\n\n", name, offer.Code, offer.Address)
	if j.open != nil {
		if err := j.open(ctx, offer.Address); err != nil {
			_, _ = fmt.Fprintf(j.out, "The browser did not open (%v). Open the page yourself.\n", err)
		}
	}
	_, _ = fmt.Fprintf(j.out, "Waiting until somebody confirms it there. The code works for %d minutes.\n", offer.Seconds/60)
	return server.Await(ctx, offer)
}

// exposed reports whether what is sent to an address can be read on its way.
func exposed(address string) bool {
	u, err := url.Parse(address)
	return err != nil || u.Scheme != "https" && !loopback.Host(u.Hostname())
}

// leave takes this computer off the list of a server. When that fails the person
// can still do it there, and is told so.
func (j joiner) leave(ctx context.Context, server client.Server, token string) {
	if err := server.Leave(ctx, token); err != nil {
		_, _ = fmt.Fprintf(j.out, "%s could not be told (%v). Disconnect the computer there, under Account.\n", server, err)
	}
}

// forget undoes join. It reports whether there was a server.
func (j joiner) forget(ctx context.Context) (bool, error) {
	was, joined, err := j.kept.Membership()
	if err != nil || !joined {
		// What cannot be read is of no use, and would be in the way of the next one.
		return false, errors.Join(err, j.kept.Delete())
	}
	token, err := j.kept.Token()
	if err != nil {
		return true, err
	}
	if err := j.kept.Delete(); err != nil {
		return true, err
	}
	j.leave(ctx, was.Server, token)
	_, _ = fmt.Fprintf(j.out, "Disconnected from %s.\n", was.Server)
	return true, nil
}

// show says which server this computer is connected to and as whom, and asks the
// server whether that is still so. It reports whether there is one.
func (j joiner) show(ctx context.Context) (bool, error) {
	m, joined, err := j.kept.Membership()
	if err != nil || !joined {
		return false, err
	}
	token, err := j.kept.Token()
	if err != nil {
		return true, err
	}
	now, err := m.Server.Account(ctx, token)
	if errors.Is(err, client.ErrGone) {
		_, _ = fmt.Fprintf(j.out, "No longer connected to %s; run 'wallfacer auth login --server %s'.\n", m.Server, m.Server)
		return true, nil
	}
	if err != nil {
		_, _ = fmt.Fprintf(j.out, "%s\nWhether that is still so is not known: %v.\n", describe(m), err)
		return true, nil
	}
	_, _ = fmt.Fprintln(j.out, describe(client.Membership{Server: m.Server, Account: now}))
	return true, nil
}

// plainText writes text without what would steer the terminal. Names, codes and
// refusals come from a server, and nobody says that it is a good one.
type plainText struct{ io.Writer }

func (t plainText) Write(text []byte) (int, error) {
	plain := bytes.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' {
			return -1
		}
		return r
	}, text)
	if _, err := t.Writer.Write(plain); err != nil {
		return 0, err
	}
	return len(text), nil
}

func describe(m client.Membership) string {
	return fmt.Sprintf("Connected to %s.\n  person:       %s\n  organization: %s\n  computer:     %s", m.Server, m.Person, m.Organization, m.Computer)
}

// computerName is what this computer calls itself.
func computerName() string {
	name, err := os.Hostname()
	if err != nil {
		name = ""
	}
	return cmp.Or(name, "computer")
}
