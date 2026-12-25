// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/jwt"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"

	"latere.ai/x/pkg/authkit/oidc"
)

// account is the sign-in of the server: the client of the identity service, and
// what it takes to accept and to obtain that service's tokens.
//
// It is always there. The defaults name the public "wallfacer" client, which has
// no secret, so a plain `wallfacer run` offers a sign-in without any setup, and
// each AUTH_* variable overrides one of them. Cloud mode decides only whether a
// sign-in is forced.
type account struct {
	config oidc.Config
	client *oidc.Client
	// audience is the one audience a token must be made out to for this API:
	// AUTH_AUDIENCE, or the client id. A login token and a token for another
	// service are refused. A local instance reaches the API of another one with
	// a token it has minted for this audience from its own session.
	audience  string
	validator *jwt.Validator
	// tokens keeps the login of this machine, which `wallfacer auth login` and
	// the latere command line share. It is nil when no file can hold it, and in
	// cloud mode, where a login belongs to the person who sent the request and
	// is used for nobody else.
	tokens cli.TokenStore
	// ownRedirect is set when the redirect URL was derived from the listen
	// address. One that was configured names the address the server is reached
	// on, whatever port it listens on.
	ownRedirect bool
}

func newAccount(settings serverSettings, addr, configDir string) (account, error) {
	configured := oidc.Config{
		AuthURL:      settings.lookup("AUTH_URL"),
		ClientID:     settings.lookup("AUTH_CLIENT_ID"),
		ClientSecret: settings.lookup("AUTH_CLIENT_SECRET"),
		RedirectURL:  settings.lookup("AUTH_REDIRECT_URL"),
		CookieKey:    settings.lookup("AUTH_COOKIE_KEY"),
	}
	config, err := resolveAuthConfig(configured, addr, configDir)
	if err != nil {
		return account{}, fmt.Errorf("auth: resolve configuration: %w", err)
	}
	client := oidc.New(config)
	if client == nil {
		return account{}, errors.New("auth: client construction failed; check AUTH_* configuration")
	}
	audience := cmp.Or(settings.lookup("AUTH_AUDIENCE"), config.ClientID)
	a := account{
		config:      config,
		client:      client,
		audience:    audience,
		validator:   auth.BuildValidator(config, settings.lookup("AUTH_JWKS_URL"), settings.lookup("AUTH_ISSUER"), audience),
		ownRedirect: configured.RedirectURL == "",
	}
	if !settings.cloudMode {
		a.tokens = newCoordinationTokenStore()
	}
	return a, nil
}

// offerDeviceSignIn lets the console sign in with a device code (RFC 8628). The
// session it ends in is encrypted by the same client as one from /callback, and
// the token goes to the store the rest of this machine reads. In cloud mode it
// is not offered: the browser is sent to /login there, and the server has no
// place for one user's token.
func offerDeviceSignIn(h *handler.Handler, a account) {
	if a.tokens != nil {
		h.SetDeviceAuth(&handler.DeviceAuth{OIDC: a.client, Store: a.tokens})
	}
}

// connectGitHub gives the console the GitHub connection of the signed-in
// account. The credential comes from the identity service, which is asked with
// the login of this machine or, when it keeps none, with the session of the
// request.
func connectGitHub(h *handler.Handler, configDir string, a account) {
	if tokens, err := github.NewFileStore(filepath.Join(configDir, "github")); err != nil {
		logger.Main.Warn("github: token store unavailable", "error", err)
	} else {
		h.SetGitHub(&github.Provider{Store: tokens})
	}
	login := func(ctx context.Context) (string, error) { return auth.SessionToken(ctx), nil }
	if a.tokens != nil {
		login = func(context.Context) (string, error) {
			token, err := a.tokens.Load()
			if err != nil || token == nil {
				return "", err
			}
			return token.AccessToken, nil
		}
	}
	h.SetGitHubBroker(&github.HTTPBroker{AuthBaseURL: a.config.AuthURL, TokenSource: login})
}

// switchOffStrayRedirect switches the redirect sign-in off when the redirect URL
// derived from the requested address does not name port, which happens when the
// requested one was taken. The identity service would send the browser, with the
// authorization code, to whatever holds that port, often another wallfacer. The
// sign-in with a device code needs no redirect and stays.
func switchOffStrayRedirect(h *handler.Handler, a account, requested string, port int) {
	if !a.ownRedirect {
		return
	}
	reason := redirectPortMismatch(a.config.RedirectURL, port)
	if reason == "" {
		return
	}
	logger.Main.Warn("auth: redirect sign-in is off for this instance: the default redirect URL does not lead to the bound port",
		"reason", reason, "redirect_url", a.config.RedirectURL, "requested_addr", requested, "bound_port", port)
	h.SetRedirectSignInOff(map[string]any{
		"reason":       reason,
		"redirect_url": a.config.RedirectURL,
		"bound_port":   port,
	})
}

// resolveAuthConfig fills the AUTH_* config with public-client defaults so a
// plain `wallfacer run` signs in through the browser with no env setup. Any
// field already set (shell env or .env) is preserved. The default is the
// secret-less "wallfacer" public client; its session-cookie key is generated
// once and persisted under configDir. A loopback HTTP callback serves cookies
// insecurely (pkg/oidc then drops the __Host- prefix) since browsers reject
// Secure cookies over plain HTTP.
func resolveAuthConfig(cfg oidc.Config, addr, configDir string) (oidc.Config, error) {
	if cfg.AuthURL == "" {
		cfg.AuthURL = "https://auth.latere.ai"
	}
	if cfg.ClientID == "" {
		cfg.ClientID = "wallfacer"
	}
	// No audience is requested at login: the session token is the issuer's,
	// and the API is reached with an actor token minted for this service.
	cfg.Audience = ""
	if cfg.RedirectURL == "" {
		cfg.RedirectURL = defaultRedirectURL(addr)
	}
	if len(cfg.Scopes) == 0 {
		cfg.Scopes = []string{"openid", "email", "profile", "offline_access"}
	}
	// A public client has no secret to derive the cookie key from, so generate
	// and persist a local one. An explicit AUTH_COOKIE_KEY or AUTH_CLIENT_SECRET
	// (confidential client) takes precedence and skips this.
	if cfg.ClientSecret == "" && cfg.CookieKey == "" {
		key, err := loadOrCreateCookieKey(configDir)
		if err != nil {
			return cfg, fmt.Errorf("cookie key: %w", err)
		}
		cfg.CookieKey = key
	}
	if strings.HasPrefix(cfg.RedirectURL, "http://") {
		cfg.InsecureCookies = true
	}
	return cfg, nil
}

// defaultRedirectURL derives the OAuth callback URL from the listen address.
// A loopback or empty host yields http://localhost:<port>/callback (matching
// the redirect registered for the seeded "wallfacer" public client); any other
// host is assumed to terminate TLS and uses https.
func defaultRedirectURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		host, port = "localhost", "8080"
	}
	switch host {
	case "", "0.0.0.0", "::", "[::]", "127.0.0.1", "::1", "localhost":
		return fmt.Sprintf("http://localhost:%s/callback", port)
	default:
		return "https://" + net.JoinHostPort(host, port) + "/callback"
	}
}

// redirectPortMismatch reports why redirectURL cannot receive the OAuth
// callback on a listener bound to boundPort, or "" when it names that port.
// The ports differ when the requested port was taken and the listener fell
// back to a free one, and when port 0 was requested.
func redirectPortMismatch(redirectURL string, boundPort int) string {
	u, err := url.Parse(redirectURL)
	if err != nil {
		return fmt.Sprintf("redirect URL does not parse: %v", err)
	}
	if u.Port() != strconv.Itoa(boundPort) {
		return fmt.Sprintf("redirect URL names port %q, the listener is bound to port %d", u.Port(), boundPort)
	}
	return ""
}

// loadOrCreateCookieKey returns a stable hex-encoded 32-byte key for encrypting
// the session cookie of a public (secret-less) client, persisted at
// <configDir>/cookie-key so sessions survive a restart. Generated on first use.
func loadOrCreateCookieKey(configDir string) (string, error) {
	return loadOrCreateSecret(filepath.Join(configDir, "cookie-key"), "cookie key")
}
