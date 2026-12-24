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
	"strings"
	"syscall"
	"time"

	"golang.org/x/oauth2"

	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"
)

// RunAuth dispatches the `wallfacer auth` subcommand:
//
//	wallfacer auth login    — RFC 8628 device-code sign-in
//	wallfacer auth logout   — remove the locally stored token
//	wallfacer auth whoami   — print the saved principal_id and org_id
//
// The token is stored at <UserConfigDir>/latere/token.json, the same
// location latere-cli uses, so a single login carries over between both
// tools and wallfacer's local-mode web UI.
func RunAuth(_ string, args []string) {
	if len(args) == 0 {
		printAuthUsage()
		os.Exit(2)
	}
	switch args[0] {
	case "login":
		if err := runAuthLogin(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "wallfacer auth login:", err)
			os.Exit(1)
		}
	case "logout":
		if err := runAuthLogout(); err != nil {
			fmt.Fprintln(os.Stderr, "wallfacer auth logout:", err)
			os.Exit(1)
		}
	case "whoami":
		if err := runAuthWhoami(); err != nil {
			fmt.Fprintln(os.Stderr, "wallfacer auth whoami:", err)
			os.Exit(1)
		}
	case "-help", "--help", "-h":
		printAuthUsage()
	default:
		fmt.Fprintf(os.Stderr, "wallfacer auth: unknown command %q\n\n", args[0])
		printAuthUsage()
		os.Exit(2)
	}
}

func printAuthUsage() {
	fmt.Fprintf(os.Stderr, `Authenticate the wallfacer CLI (and local-mode web UI) against
auth.latere.ai using the RFC 8628 device-authorization flow.

Usage:
  wallfacer auth login    Sign in (opens a browser for confirmation)
  wallfacer auth logout   Remove the locally stored token
  wallfacer auth whoami   Print the saved principal_id and org_id

Flags (login):
  --no-browser   Do not open the verification URL automatically.
  --org=<uuid>   Sign in scoped to the given org_id ("" for personal).

The token is stored at <UserConfigDir>/latere/token.json and shared
with the latere CLI; signing in here carries over to %s.
`, "latere auth")
}

func runAuthLogin(args []string) error {
	fs := flag.NewFlagSet("auth login", flag.ExitOnError)
	authURL := fs.String("auth-url", cmp.Or(os.Getenv("AUTH_URL"), "https://auth.latere.ai"), "auth service base URL")
	clientID := fs.String("client-id", cmp.Or(os.Getenv("AUTH_CLIENT_ID"), "wallfacer-cli"), "OAuth client id")
	scopes := fs.String("scopes", "openid email profile offline_access", "space-separated scopes")
	orgID := fs.String("org", "", "scope login to this org_id (empty string = personal context)")
	personal := fs.Bool("personal", false, "force personal context (same as --org=\"\"; not with an --org)")
	noBrowser := fs.Bool("no-browser", false, "do not open the browser automatically")
	_ = fs.Parse(args)
	if *personal && *orgID != "" {
		return errors.New("--personal and --org name two different contexts; use one of them")
	}

	storePath, err := cli.DefaultFileTokenStorePath()
	if err != nil {
		return fmt.Errorf("locate token store: %w", err)
	}
	store, err := cli.NewFileTokenStore(storePath)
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := dcc.Login(ctx); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Signed in. Token saved to", storePath)
	return nil
}

func runAuthLogout() error {
	storePath, err := cli.DefaultFileTokenStorePath()
	if err != nil {
		return err
	}
	store, err := cli.NewFileTokenStore(storePath)
	if err != nil {
		return err
	}
	if err := store.Clear(); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "Signed out.")
	return nil
}

func runAuthWhoami() error {
	storePath, err := cli.DefaultFileTokenStorePath()
	if err != nil {
		return err
	}
	store, err := cli.NewFileTokenStore(storePath)
	if err != nil {
		return err
	}
	tok, err := store.Load()
	if err != nil {
		return err
	}
	if tok == nil {
		fmt.Fprintln(os.Stderr, "not signed in (no token at", storePath+")")
		return nil
	}
	printSignIn(os.Stderr, tok, time.Now())
	return nil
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
