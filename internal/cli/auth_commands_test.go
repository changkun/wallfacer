// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"

	"latere.ai/x/pkg/authkit/cli"
)

// ownSignIn gives the test a home of its own, so the sign-in it stores is
// seen by no other test, and returns the store at the default path.
func ownSignIn(t *testing.T) *cli.FileTokenStore {
	t.Helper()
	home := t.TempDir()
	for _, k := range []string{"HOME", "USERPROFILE", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, home)
	}
	path, err := cli.DefaultFileTokenStorePath()
	if err != nil {
		t.Fatal(err)
	}
	return &cli.FileTokenStore{Path: path}
}

// TestCommand_AuthLogin follows a device sign-in to the stored token.
func TestCommand_AuthLogin(t *testing.T) {
	ids, store := newIdentityService(t), ownSignIn(t)
	t.Setenv("AUTH_URL", ids.URL)
	t.Setenv("AUTH_CLIENT_ID", "client-from-env")

	out := captureStderr(func() { RunAuth("", []string{"login", "--no-browser", "--scopes", "openid,profile"}) })

	for _, want := range []string{"https://sign.in/device", "ABCD-EFGH", "Signed in. Token saved to " + store.Path} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "login-new") {
		t.Errorf("the token was printed:\n%s", out)
	}
	tok, err := store.Load()
	if err != nil || tok == nil || tok.AccessToken != "login-new" || tok.RefreshToken != "refresh-new" || !tok.Valid() {
		t.Errorf("stored token = %+v, %v; want the one the service issued", tok, err)
	}
	asked, _ := ids.asked("/device/code")
	if want := (url.Values{"client_id": {"client-from-env"}, "scope": {"openid profile"}}); len(asked) != 1 || !maps.EqualFunc(asked[0], want, slices.Equal) {
		t.Errorf("device requests = %v, want one with %v", asked, want)
	}
	if asked, _ := ids.asked("/token"); len(asked) != 1 || asked[0].Get("device_code") != "device-1" {
		t.Errorf("token requests = %v, want one for device-1", asked)
	}
}

// TestCommand_AuthLoginOrganization holds which organization the sign-in asks
// for: none unless a flag says so, and the empty one for a personal context.
// The service refuses each request, which ends the command.
func TestCommand_AuthLoginOrganization(t *testing.T) {
	ids := newIdentityService(t)
	ids.refuses("/device/code")
	tests := []struct {
		name string
		args []string
		want []string // org_id values sent; nil for no org_id
	}{
		{"no flag", nil, nil},
		{"an organization", []string{"--org=org-1"}, []string{"org-1"}},
		{"an empty organization", []string{"--org="}, []string{""}},
		{"personal", []string{"--personal"}, []string{""}},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, out := runCommand(t, t.TempDir(), nil, append([]string{"auth", "login", "--no-browser", "--auth-url", ids.URL}, tt.args...)...)
			if code != 1 || !strings.Contains(out, "wallfacer auth login:") || !strings.Contains(out, "access_denied") {
				t.Errorf("exit code %d, want 1 and the service's refusal; output:\n%s", code, out)
			}
			asked, _ := ids.asked("/device/code")
			if len(asked) != i+1 {
				t.Fatalf("%d device requests, want %d", len(asked), i+1)
			}
			if got, sent := asked[i]["org_id"]; !slices.Equal(got, tt.want) || sent != (tt.want != nil) {
				t.Errorf("org_id = %q (sent %v), want %q", got, sent, tt.want)
			}
		})
	}
}

func TestCommand_AuthWhoamiAndLogout(t *testing.T) {
	store := ownSignIn(t)
	whoami := func() string { return captureStderr(func() { RunAuth("", []string{"whoami"}) }) }

	if out := whoami(); !strings.Contains(out, "not signed in") || !strings.Contains(out, store.Path) {
		t.Errorf("whoami without a sign-in = %q", out)
	}
	expiry := time.Date(2126, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := store.Save(&oauth2.Token{AccessToken: "secret-token", Expiry: expiry}); err != nil {
		t.Fatal(err)
	}
	if out := whoami(); !strings.Contains(out, "Signed in") || !strings.Contains(out, "2126-01-02 03:04:05") || strings.Contains(out, "secret-token") {
		t.Errorf("whoami = %q, want the expiry and never the token", out)
	}
	if out := captureStderr(func() { RunAuth("", []string{"logout"}) }); !strings.Contains(out, "Signed out.") {
		t.Errorf("logout = %q", out)
	}
	if out := whoami(); !strings.Contains(out, "not signed in") {
		t.Errorf("whoami after logout = %q", out)
	}
}

func TestCommand_AuthHelp(t *testing.T) {
	for _, flag := range []string{"-h", "-help", "--help"} {
		out := captureStderr(func() { RunAuth("", []string{flag}) })
		for _, want := range []string{"auth login", "auth logout", "auth whoami", "--no-browser"} {
			if !strings.Contains(out, want) {
				t.Errorf("auth %s lacks %q:\n%s", flag, want, out)
			}
		}
	}
}
