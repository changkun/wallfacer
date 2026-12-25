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

	"latere.ai/x/wallfacer/internal/joining/client"
)

// RunAuth dispatches the `wallfacer auth` subcommand:
//
//	wallfacer auth login    — sign in at latere.ai, or connect to a server
//	wallfacer auth logout   — undo it
//	wallfacer auth whoami   — print who that is
//
// The token of latere.ai is stored at <UserConfigDir>/latere/token.json, the
// same location latere-cli uses, so a single login carries over between both
// tools and wallfacer's local-mode web UI. That of a server is kept beside the
// settings of wallfacer in configDir.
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
		defer stop()
		if err := run(ctx, configDir, args[1:]); err != nil {
			fmt.Fprintf(plainText{os.Stderr}, "wallfacer auth %s: %v\n", args[0], err)
			stop()
			os.Exit(1)
		}
	case slices.Contains([]string{"-help", "--help", "-h"}, args[0]):
		printAuthUsage()
	default:
		fmt.Fprintf(os.Stderr, "wallfacer auth: unknown command %q\n\n", args[0])
		printAuthUsage()
		os.Exit(2)
	}
}

func printAuthUsage() {
	fmt.Fprint(os.Stderr, `Connect this computer to a server of your own, or sign in at latere.ai.

Usage:
  wallfacer auth login --server <address>   Connect this computer to a server
  wallfacer auth login                      Sign in at latere.ai
  wallfacer auth logout                     Undo both
  wallfacer auth whoami                     Print who you are there

Both ways to log in show a page to open in the browser.

Flags (login):
  --server=<address>  The server that 'wallfacer web' runs, such as https://wallfacer.example.com.
  --name=<name>       What the server calls this computer; its own name if left out.
  --no-browser        Do not open the page automatically.
  --org=<uuid>        Sign in at latere.ai scoped to the given org_id ("" for personal).

Flags (logout):
  --server            Disconnect from the server and stay signed in at latere.ai.

The sign-in at latere.ai is stored at <UserConfigDir>/latere/token.json and
shared with the latere CLI. The connection to a server is kept beside the env
file of wallfacer, and a running wallfacer takes it up by itself.
`)
}

func runAuthLogin(ctx context.Context, configDir string, args []string) error {
	fs := flag.NewFlagSet("auth login", flag.ExitOnError)
	server := fs.String("server", "", "address of the server to connect this computer to, in place of latere.ai")
	name := fs.String("name", computerName(), "what the server calls this computer (with --server)")
	envFile := envFileFlag(fs, configDir)
	authURL := fs.String("auth-url", cmp.Or(os.Getenv("AUTH_URL"), "https://auth.latere.ai"), "auth service base URL")
	clientID := fs.String("client-id", cmp.Or(os.Getenv("AUTH_CLIENT_ID"), "wallfacer-cli"), "OAuth client id")
	scopes := fs.String("scopes", "openid email profile offline_access", "space-separated scopes")
	orgID := fs.String("org", "", "scope login to this org_id (empty string = personal context)")
	personal := fs.Bool("personal", false, "force personal context (same as --org=\"\"; not with an --org)")
	noBrowser := fs.Bool("no-browser", false, "do not open the browser automatically")
	_ = fs.Parse(args) // it exits on an error
	if fsSet(fs, "server") {
		j := joiner{kept: client.In(*envFile), out: plainText{os.Stderr}, open: openBrowser}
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
	serverOnly := fs.Bool("server", false, "disconnect from the server and stay signed in at latere.ai")
	envFile := envFileFlag(fs, configDir)
	_ = fs.Parse(args) // it exits on an error

	joined, err := joiner{kept: client.In(*envFile), out: plainText{os.Stderr}}.forget(ctx)
	if err != nil {
		return err
	}
	if *serverOnly {
		if !joined {
			fmt.Fprintln(os.Stderr, "This computer is not connected to a server.")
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

func runAuthWhoami(ctx context.Context, configDir string, args []string) error {
	fs := flag.NewFlagSet("auth whoami", flag.ExitOnError)
	envFile := envFileFlag(fs, configDir)
	_ = fs.Parse(args) // it exits on an error

	joined, err := joiner{kept: client.In(*envFile), out: plainText{os.Stderr}}.show(ctx)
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
	case !joined:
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
		state, validity = "The sign-in has expired; run 'wallfacer auth login'.", "Token expired at "+expiry+"."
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
