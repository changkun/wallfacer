// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/auth/latere"
	"latere.ai/x/wallfacer/internal/auth/latere/login"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/homefolder"
	"latere.ai/x/wallfacer/internal/logger"
)

// account is the sign-in of this computer at Latere as the server uses it, and what it takes to
// accept the tokens of that service.
type account struct {
	// keeper is nil where a sign-in has no place.
	keeper *login.Keeper
	// audience is the one audience a token must be made out to for this API:
	// AUTH_AUDIENCE, or the client id. A login token and a token for another
	// service are refused. A local instance reaches the API of another one with
	// a token it has minted for this audience from its own sign-in.
	audience string
	// validator checks the tokens that a request carries. It is nil while no setting asks for
	// that: the person at the computer needs none.
	validator *jwt.Validator
	// redirectURL is where a browser comes back to after a sign-in.
	redirectURL string
	// ownRedirect is set when the redirect URL was derived from the listen
	// address. One that was configured names the address the server is reached
	// on, whatever port it listens on.
	ownRedirect bool
	// registered is set for the client that this program is at Latere. The service sends a
	// browser back for it to one port only.
	registered bool
}

// tokenSettings are the variables that ask for tokens of latere.ai, or of another service of its
// kind, to be accepted.
var tokenSettings = []string{
	"AUTH_URL", "AUTH_CLIENT_ID", "AUTH_CLIENT_SECRET", "AUTH_REDIRECT_URL", "AUTH_COOKIE_KEY",
	"AUTH_AUDIENCE", "AUTH_JWKS_URL", "AUTH_ISSUER", "WALLFACER_COORDINATION_URL",
}

func newAccount(ctx context.Context, settings serverSettings, addr, configDir string) account {
	config := login.Settings(settings.lookup)
	configured := config.RedirectURL
	config.AuthURL = cmp.Or(config.AuthURL, login.Service)
	config.ClientID = cmp.Or(config.ClientID, login.Client)
	config.RedirectURL = cmp.Or(configured, defaultRedirectURL(addr))
	config.CookieName = earlierSessionCookie(configDir)
	keeper, err := login.Open(ctx, config, settings.lookup("AUTH_ISSUER"))
	switch {
	case keeper == nil:
		logger.Main.Warn("nobody can sign in at Latere here", "error", err)
	case err != nil:
		logger.Main.Warn("the sign-in that an earlier Wallfacer had is not taken over", "error", err)
	}
	a := account{
		keeper: keeper, audience: cmp.Or(settings.lookup("AUTH_AUDIENCE"), config.ClientID),
		redirectURL: config.RedirectURL, ownRedirect: configured == "",
		registered: config.AuthURL == login.Service && config.ClientID == login.Client,
	}
	if slices.ContainsFunc(tokenSettings, func(name string) bool { return settings.lookup(name) != "" }) {
		a.validator = latere.BuildValidator(config, settings.lookup("AUTH_JWKS_URL"), settings.lookup("AUTH_ISSUER"), a.audience)
	}
	return a
}

// inTheNameOfThePerson has every request that names nobody be one of the person who is signed in
// on this computer: the server is theirs, and so are the pages and the devices that may use it.
// That grants nothing, so it stands behind the check of the key.
func (a account) inTheNameOfThePerson(next http.Handler) http.Handler {
	if a.keeper == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, named := auth.PrincipalFromContext(r.Context()); !named {
			if who := a.keeper.Who(); who != "" {
				r = r.WithContext(auth.WithIdentity(r.Context(), &auth.Identity{Sub: who}))
			}
		}
		next.ServeHTTP(w, r)
	})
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
	reason := redirectPortMismatch(a.redirectURL, port)
	if reason == "" && a.registered {
		reason = redirectPortMismatch(login.BrowserReturnsTo, port)
	}
	if reason == "" {
		return nil
	}
	logger.Main.Debug("a browser that signs in does not come back to this instance",
		"reason", reason, "redirect_url", a.redirectURL, "requested_addr", requested, "bound_port", port)
	return map[string]any{
		"reason":       reason,
		"redirect_url": a.redirectURL,
		"bound_port":   port,
	}
}

// earlierSessionCookie is the name of the cookie in which an earlier Wallfacer had the sign-in of a
// browser. It came from the folder of the settings, by the path that this had first, because
// browsers keep one cookie of a name for all ports of a host.
func earlierSessionCookie(configDir string) string {
	mark := sha256.Sum256([]byte(homefolder.Known(configDir)))
	return oidc.SessionCookieName + "-" + hex.EncodeToString(mark[:4])
}

// defaultRedirectURL derives the OAuth callback URL from the listen address.
// A loopback or empty host yields http://localhost:<port>/callback; any other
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
