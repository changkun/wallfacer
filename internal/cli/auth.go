// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/backup"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/migrate"
)

// RunAuth dispatches the `neutron auth` subcommand:
//
//	neutron auth login    — sign in at latere.ai, or connect to a server
//	neutron auth logout   — undo it
//	neutron auth whoami   — print who that is
//
// The token of latere.ai is stored at <UserConfigDir>/latere/token.json, the
// same location latere-cli uses, so a single login carries over between both
// tools and Neutron's local-mode web UI. That of a server is kept beside the
// settings of Neutron in configDir.
func RunAuth(configDir string, args []string) {
	if len(args) == 0 {
		printAuthUsage()
		os.Exit(2)
	}
	commands := map[string]func(ctx context.Context, configDir string, args []string) error{
		"login": runAuthLogin, "logout": runAuthLogout, "whoami": runAuthWhoami,
	}
	switch run, known := commands[args[0]]; {
	case known:
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		err := run(ctx, configDir, args[1:])
		stop()
		if err != nil {
			_, _ = fmt.Fprintf(plainText{os.Stderr}, "neutron auth %s: %v\n", args[0], err)
			os.Exit(1)
		}
	case slices.Contains([]string{"-help", "--help", "-h"}, args[0]):
		printAuthUsage()
	default:
		fmt.Fprintf(os.Stderr, "neutron auth: unknown command %q\n\n", args[0])
		printAuthUsage()
		os.Exit(2)
	}
}

func printAuthUsage() {
	fmt.Fprint(os.Stderr, `Connect this computer to a server of your own, or sign in at latere.ai.

Usage:
  neutron auth login --server <address>   Connect this computer to an organization at a server
  neutron auth login                      Sign in at latere.ai
  neutron auth logout                     Undo both
  neutron auth whoami                     Print who you are there

Both ways to log in show a page to open in the browser. A computer can be connected to
several organizations, at one server or at several.

Flags (login):
  --server=<address>  The server that 'neutron web' runs, such as https://neutron.example.com.
  --name=<name>       What the server calls this computer; its own name if left out.
  --no-browser        Do not open the page automatically.
  --org=<uuid>        Sign in at latere.ai scoped to the given org_id ("" for personal).

Flags (logout):
  --server            Disconnect from all servers and stay signed in at latere.ai.
  --server <address>  The same for the organizations at one server.

The sign-in at latere.ai is stored at <UserConfigDir>/latere/token.json and
shared with the latere CLI. The connections to servers are kept beside the env
file of Neutron, and a running Neutron takes them up by itself.
`)
}

// joinerIn returns what connects this computer to servers, and keeps that beside the env file.
func joinerIn(p backup.Place) (joiner, error) {
	if err := migrate.Organizations(p); err != nil {
		return joiner{}, err
	}
	return joiner{kept: client.In(p.EnvFile), out: plainText{os.Stderr}}, nil
}

func runAuthLogin(ctx context.Context, configDir string, args []string) error {
	fs := flag.NewFlagSet("auth login", flag.ExitOnError)
	server := fs.String("server", "", "address of the server to connect this computer to, in place of latere.ai")
	name := fs.String("name", client.ComputerName(), "what the server calls this computer (with --server)")
	home, envFile := homeFlag(fs), envFileFlag(fs)
	authURL := fs.String("auth-url", cmp.Or(os.Getenv("AUTH_URL"), "https://auth.latere.ai"), "auth service base URL")
	clientID := fs.String("client-id", cmp.Or(os.Getenv("AUTH_CLIENT_ID"), "wallfacer-cli"), "OAuth client id")
	scopes := fs.String("scopes", "openid email profile offline_access", "space-separated scopes")
	orgID := fs.String("org", "", "scope login to this org_id (empty string = personal context)")
	personal := fs.Bool("personal", false, "force personal context (same as --org=\"\"; not with an --org)")
	noBrowser := fs.Bool("no-browser", false, "do not open the browser automatically")
	_ = fs.Parse(args) // it exits on an error
	if fsSet(fs, "server") {
		if err := refuseTaken(fs); err != nil {
			return err
		}
		j, err := joinerIn(placeOf(configDir, *home, "", *envFile))
		if err != nil {
			return err
		}
		j.open = openBrowser
		if *noBrowser {
			j.open = nil
		}
		return j.join(ctx, *server, *name)
	}
	if *personal && *orgID != "" {
		return errors.New("--personal and --org name two different contexts; use one of them")
	}

	store, err := latereStore()
	if err != nil {
		return err
	}

	client := oidc.New(oidc.Config{
		AuthURL:  *authURL,
		ClientID: *clientID,
		Scopes:   splitFields(*scopes),
	})
	if client == nil {
		return errors.New("oidc: missing AuthURL or ClientID")
	}

	dcc := cli.NewDeviceCodeClient(client, store)
	dcc.Output = os.Stderr
	if *noBrowser {
		dcc.OpenBrowser = func(string) error { return nil }
	}
	if *personal || fsSet(fs, "org") {
		dcc.ExtraParams = url.Values{"org_id": []string{*orgID}}
	}

	if err := dcc.Login(ctx); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Signed in. Token saved to", store.Path)
	return nil
}

func runAuthLogout(ctx context.Context, configDir string, args []string) error {
	fs := flag.NewFlagSet("auth logout", flag.ExitOnError)
	var servers serverFlag
	fs.Var(&servers, "server", "disconnect from all servers, or from the one with the `address` behind it, and stay signed in at latere.ai")
	home, envFile := homeFlag(fs), envFileFlag(fs)
	_ = fs.Parse(args) // it exits on an error

	server, err := servers.address(fs.Arg(0))
	if err != nil {
		return err
	}
	j, err := joinerIn(placeOf(configDir, *home, "", *envFile))
	if err != nil {
		return err
	}
	left, err := j.leave(ctx, server)
	if err != nil {
		return err
	}
	if servers.set {
		if left == 0 {
			fmt.Fprintln(os.Stderr, "This computer is not connected to "+cmp.Or(string(server), "a server")+".")
		}
		return nil
	}
	store, err := latereStore()
	if err != nil {
		return err
	}
	if err := store.Clear(); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Signed out.")
	return nil
}

// serverFlag is the --server of a logout, which stands alone or has the address of a server.
type serverFlag struct {
	set bool
	one string
}

func (s *serverFlag) String() string { return s.one }

// IsBoolFlag lets it stand alone. An address behind it is then an argument.
func (s *serverFlag) IsBoolFlag() bool { return true }

func (s *serverFlag) Set(value string) error {
	s.set = true
	if value != "true" {
		s.one = value
	}
	return nil
}

// address returns the server that is meant, with the argument behind the flag, and "" for
// all of them.
func (s *serverFlag) address(argument string) (client.Server, error) {
	one := cmp.Or(s.one, argument)
	if one == "" {
		return "", nil
	}
	if !s.set {
		return "", fmt.Errorf("what is %q? The address of a server stands behind --server", one)
	}
	address, err := joining.ServerAddress(one)
	return client.Server(address), err
}

func runAuthWhoami(ctx context.Context, configDir string, args []string) error {
	fs := flag.NewFlagSet("auth whoami", flag.ExitOnError)
	home, envFile := homeFlag(fs), envFileFlag(fs)
	_ = fs.Parse(args) // it exits on an error

	j, err := joinerIn(placeOf(configDir, *home, "", *envFile))
	if err != nil {
		return err
	}
	joined, err := j.show(ctx)
	if err != nil {
		return err
	}
	store, err := latereStore()
	if err != nil {
		return err
	}
	tok, err := store.Load()
	if err != nil {
		return err
	}
	switch {
	case tok != nil:
		printSignIn(os.Stderr, tok, time.Now())
	case joined == 0:
		fmt.Fprintln(os.Stderr, "not signed in (no token at", store.Path+")")
	}
	return nil
}

// latereStore holds the sign-in at latere.ai, which the latere CLI shares.
func latereStore() (*cli.FileTokenStore, error) {
	path, err := cli.DefaultFileTokenStorePath()
	if err != nil {
		return nil, fmt.Errorf("locate token store: %w", err)
	}
	return cli.NewFileTokenStore(path)
}

// printSignIn writes who tok belongs to and whether it still holds at now. The
// token itself is not written, so it does not leak into logs; `latere auth
// print-token` is the supported way to get it.
func printSignIn(w io.Writer, tok *oauth2.Token, now time.Time) {
	var claims struct {
		Sub   string `json:"sub"`
		OrgID string `json:"org_id"`
	}
	principal, org := "unknown (the token does not name one)", "unknown (the token does not name one)"
	// The claims are only shown, so the signature need not be checked here. A
	// token that is no JWT names nobody.
	if err := jwt.DecodePayload(tok.AccessToken, &claims); err == nil && claims.Sub != "" {
		principal, org = claims.Sub, cmp.Or(claims.OrgID, "none (personal)")
	}

	expiry := tok.Expiry.Format("2006-01-02 15:04:05 MST")
	state, validity := "Signed in.", "Token expires at "+expiry+"."
	switch {
	case tok.Expiry.IsZero():
		validity = "Token has no expiry."
	case now.After(tok.Expiry) && tok.RefreshToken != "":
		validity = "Token expired at " + expiry + "; the next use renews it."
	case now.After(tok.Expiry):
		state, validity = "The sign-in has expired; run 'neutron auth login'.", "Token expired at "+expiry+"."
	}
	_, _ = fmt.Fprintf(w, "%s\n  principal_id: %s\n  org_id:       %s\n%s\n", state, principal, org, validity)
}

// splitFields splits s on spaces, commas, tabs and newlines, discarding empty
// fields. Used to parse OAuth scope lists.
func splitFields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == ',' || r == '\t' || r == '\n'
	})
}

// fsSet reports whether a flag was explicitly set on the command line.
func fsSet(fs *flag.FlagSet, name string) bool {
	found := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}
