// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"

	"latere.ai/x/pkg/authkit/oidc"
)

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
		return fmt.Sprintf("https://%s:%s/callback", host, port)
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
