// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth/latere"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/homefolder"
	"latere.ai/x/wallfacer/internal/logger"
)

// account is the sign-in of the server: the client of the identity service, and
// what it takes to accept and to obtain that service's tokens.
//
// Its zero value offers no sign-in: a board on the person's own computer needs
// none. Once one of signInSettings is set there is one, and the defaults name the
// public "wallfacer" client of latere.ai, which has no secret, for the rest.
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
	// the latere command line share. It is nil when no file can hold it.
	tokens cli.TokenStore
	// ownRedirect is set when the redirect URL was derived from the listen
	// address. One that was configured names the address the server is reached
	// on, whatever port it listens on.
	ownRedirect bool
}

// signInSettings are the variables that ask for a sign-in at latere.ai or at
// another service of its kind. The comments that go over
// WALLFACER_COORDINATION_URL are written in the name of the one who signs in.
var signInSettings = []string{
	"AUTH_URL", "AUTH_CLIENT_ID", "AUTH_CLIENT_SECRET", "AUTH_REDIRECT_URL", "AUTH_COOKIE_KEY",
	"AUTH_AUDIENCE", "AUTH_JWKS_URL", "AUTH_ISSUER", "WALLFACER_COORDINATION_URL",
}

func newAccount(settings serverSettings, addr, configDir string) (account, error) {
	if !slices.ContainsFunc(signInSettings, func(name string) bool { return settings.lookup(name) != "" }) {
		return account{}, nil
	}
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
	return account{
		config:      config,
		client:      client,
		audience:    audience,
		validator:   latere.BuildValidator(config, settings.lookup("AUTH_JWKS_URL"), settings.lookup("AUTH_ISSUER"), audience),
		tokens:      newCoordinationTokenStore(),
		ownRedirect: configured.RedirectURL == "",
	}, nil
}

// routes returns what answers the console about the account. Beside the sign-in
// of the browser it offers one with a code (RFC 8628). The session that ends in
// is encrypted by the same client, and the token goes to the store that the rest
// of this machine reads.
func (a account) routes() accountRoutes {
	if a.client == nil {
		return accountRoutes{}
	}
	routes := accountRoutes{provider: a.client, tokens: a.tokens}
	if a.tokens != nil {
		routes.device = &deviceAuth{OIDC: a.client, Store: a.tokens}
	}
	return routes
}

// newGitHub returns the connection to GitHub of the person whose computer this is.
// The settings can name another app at any time.
func newGitHub(envFile string) *github.Connection {
	app := func() github.App {
		cfg, err := envconfig.Parse(envFile)
		if err != nil {
			logger.Main.Warn("github: the settings cannot be read", "error", err)
		}
		if cfg.GitHubClientID == "" {
			return github.Public
		}
		return github.App{URL: cfg.GitHubURL, ClientID: cfg.GitHubClientID, Name: cfg.GitHubApp}
	}
	return github.NewConnection(app, envconfig.Secret{EnvFile: envFile, Name: githubSecret})
}

// strayRedirect returns why the redirect URL does not lead back to this server,
// or nil when it does. The one derived from the requested address does not when
// that port was taken. The identity service would send the browser, with the
// authorization code, to whatever holds it, often another wallfacer.
func strayRedirect(a account, requested string, port int) map[string]any {
	if !a.ownRedirect {
		return nil
	}
	reason := redirectPortMismatch(a.config.RedirectURL, port)
	if reason == "" {
		return nil
	}
	logger.Main.Warn("auth: redirect sign-in is off for this instance: the default redirect URL does not lead to the bound port",
		"reason", reason, "redirect_url", a.config.RedirectURL, "requested_addr", requested, "bound_port", port)
	return map[string]any{
		"reason":       reason,
		"redirect_url": a.config.RedirectURL,
		"bound_port":   port,
	}
}

// resolveAuthConfig fills the AUTH_* config with public-client defaults, so one
// variable is enough to sign in through the browser. Any field already set
// (shell env or .env) is preserved. The default is the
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
	cfg.CookieName = sessionCookieName(configDir)
	return cfg, nil
}

// sessionCookieName names the session cookie after the folder of the settings, by the path that it
// had first: a person stays signed in when it is moved.
// Browsers keep one cookie of a name for all ports of a host, so under the same
// name a sign-in at one server would end the session at another one of the same
// computer.
func sessionCookieName(configDir string) string {
	mark := sha256.Sum256([]byte(homefolder.Known(configDir)))
	return oidc.SessionCookieName + "-" + hex.EncodeToString(mark[:4])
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
