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

// A joiner connects this computer to organizations at servers of the person's own, and
// tells them on out what happens.
type joiner struct {
	kept client.Kept
	out  io.Writer
	// open shows a page in the browser of the person. It is nil when they do that
	// themselves.
	open func(ctx context.Context, address string) error
}

// join connects this computer, under a name, to the server at an address. A person who is
// signed in there confirms it in a browser, for one of their organizations.
func (j joiner) join(ctx context.Context, address, name string) error {
	address, err := joining.ServerAddress(address)
	if err != nil {
		return err
	}
	if _, err := j.kept.Memberships(); err != nil {
		return fmt.Errorf("%w; 'wallfacer auth logout --server' begins anew", err)
	}
	server := client.Server(address)
	offer, err := j.ask(ctx, server, name)
	if errors.Is(err, client.ErrNoSignIn) {
		return fmt.Errorf("%s: %w; whoever runs it turns one on with WALLFACER_SIGNIN and WALLFACER_URL", server, err)
	}
	if err != nil {
		return err
	}
	m, err := j.kept.Finish(ctx, server, offer)
	if err := j.told(err); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(j.out, describe(m))
	return nil
}

// ask has a server make a code for this computer, and says where a person confirms it.
func (j joiner) ask(ctx context.Context, server client.Server, name string) (joining.Offer, error) {
	if exposed(string(server)) {
		_, _ = fmt.Fprintf(j.out, "Warning: %s does not begin with https://, so others on the network can read what goes there.\n", server)
	}
	offer, err := server.Ask(ctx, name)
	if err != nil {
		return joining.Offer{}, err
	}
	_, _ = fmt.Fprintf(j.out, "To connect this computer as %q, open this page and check that it shows the code %s:\n\n  %s\n\n", name, offer.Code, offer.Address)
	if j.open != nil {
		if err := j.open(ctx, offer.Address); err != nil {
			_, _ = fmt.Fprintf(j.out, "The browser did not open (%v). Open the page yourself.\n", err)
		}
	}
	_, _ = fmt.Fprintf(j.out, "Waiting until somebody confirms it there. The code works for %d minutes.\n", offer.Seconds/60)
	return offer, nil
}

// exposed reports whether what is sent to an address can be read on its way.
func exposed(address string) bool {
	u, err := url.Parse(address)
	return err != nil || u.Scheme != "https" && !loopback.Host(u.Hostname())
}

// told takes what is no failure out of an error: that a server does not know that this
// computer has left it. The person can still say so there, and is told how.
func (j joiner) told(err error) error {
	if untold, ok := errors.AsType[*client.Untold](err); ok {
		_, _ = fmt.Fprintf(j.out, "%s could not be told (%v). Disconnect the computer there, under Account.\n", untold.Server, untold.Err)
		return nil
	}
	return err
}

// leave undoes join for the organizations at a server, or for all when it is empty. It
// returns how many there were.
func (j joiner) leave(ctx context.Context, server client.Server) (int, error) {
	all, err := j.kept.Memberships()
	if err != nil {
		return 0, errors.Join(err, j.kept.Forget()) // what cannot be read is of no use
	}
	left := 0
	for _, m := range all {
		if server != "" && m.Server != server {
			continue
		}
		if err := j.told(j.kept.Leave(ctx, m)); err != nil {
			return left, err
		}
		_, _ = fmt.Fprintf(j.out, "Disconnected from %s.\n", nameOf(m))
		left++
	}
	return left, nil
}

// show says which organizations this computer is connected to and as whom, and asks their
// servers whether that is still so. It returns how many there are.
func (j joiner) show(ctx context.Context) (int, error) {
	all, err := j.kept.Memberships()
	if err != nil {
		return 0, err
	}
	for _, m := range all {
		if err := j.showOne(ctx, m); err != nil {
			return 0, err
		}
	}
	return len(all), nil
}

func (j joiner) showOne(ctx context.Context, m client.Membership) error {
	token, err := j.kept.Token(m)
	if err != nil {
		return err
	}
	now, err := m.Server.Account(ctx, token)
	switch {
	case errors.Is(err, client.ErrGone):
		_, _ = fmt.Fprintf(j.out, "No longer connected to %s; run 'wallfacer auth login --server %s'.\n", nameOf(m), m.Server)
	case err != nil:
		_, _ = fmt.Fprintf(j.out, "%s\nWhether that is still so is not known: %v.\n", describe(m), err)
	default:
		_, _ = fmt.Fprintln(j.out, describe(client.Membership{Server: m.Server, Account: now}))
	}
	return nil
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

// nameOf tells the organizations at one server apart.
func nameOf(m client.Membership) string {
	if m.Organization == "" {
		return string(m.Server)
	}
	return fmt.Sprintf("%s (%s)", m.Server, m.Organization)
}

// computerName is what this computer calls itself.
func computerName() string {
	name, err := os.Hostname()
	if err != nil {
		name = ""
	}
	return cmp.Or(name, "computer")
}
