// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// optIn is whether this computer may connect to the servers that people share work over.
// While it may not, nothing is sent and nothing is asked. The choice is in a file, so it is
// the same after a restart.
type optIn struct {
	on   atomic.Bool
	path string
}

func (o *optIn) is() bool { return o.on.Load() }

func (o *optIn) set(on bool) error {
	text := "0"
	if on {
		text = "1"
	}
	if err := wholefile.Write(o.path, []byte(text), 0o600); err != nil {
		return fmt.Errorf("keep whether this computer connects to servers: %w", err)
	}
	o.on.Store(on)
	return nil
}

// load takes the choice of the person, or, before there is one, what configured says, the
// value of WALLFACER_COORDINATION. Without either it is on: nothing is sent before somebody
// has joined an organization or signed in.
func (o *optIn) load(path, configured string) {
	o.path = path
	if text, err := os.ReadFile(path); err == nil {
		o.on.Store(strings.TrimSpace(string(text)) == "1")
		return
	}
	o.on.Store(!slices.Contains([]string{"0", "false", "FALSE", "no", "off"}, configured))
}

// latereToken returns what gives the token that a server of
// WALLFACER_COORDINATION_URL is shown, or nil when no token can be kept here.
func latereToken(ctx context.Context, a account) func() (string, bool) {
	if a.tokens == nil {
		return nil
	}
	// The client refreshes an expired access token using the stored refresh token,
	// so a long-running instance stays connected past token expiry.
	oidcClient := oidc.New(oidc.Config{AuthURL: a.config.AuthURL, ClientID: a.config.ClientID})
	return coordinationTokenFunc(ctx, a.tokens, oidcClient, coordinationMinter(oidcClient, a.audience))
}

// newCoordinationTokenStore opens the persisted token store the connector reads
// and the session bridge writes (the same path `wallfacer auth login` and the
// latere CLI use). Returns nil on failure; the connector then stays disabled.
func newCoordinationTokenStore() cli.TokenStore {
	p, err := cli.DefaultFileTokenStorePath()
	if err != nil {
		return nil
	}
	store, err := cli.NewFileTokenStore(p)
	if err != nil {
		return nil
	}
	return store
}

// sessionTokenBridge persists a browser cookie session's token into the
// connector's token store. The UI "Sign in" uses the OIDC cookie flow, which
// authenticates the browser but never writes the device-code token.json the
// connector reads, so without this bridge a user who signed in via the UI would
// still see "coordination unavailable". On any authenticated request the bridge
// copies the session's (already-refreshed) access + refresh token to the store,
// so signing in via the UI enables the outbound connection automatically.
type sessionTokenBridge struct {
	client *oidc.Client
	store  cli.TokenStore
	last   atomic.Value // string: last access token written, to skip redundant saves
}

func newSessionTokenBridge(client *oidc.Client, store cli.TokenStore) *sessionTokenBridge {
	return &sessionTokenBridge{client: client, store: store}
}

// wrap returns middleware that mirrors the cookie session token into the store.
// A nil client or store (auth not configured) returns next unchanged, and an
// anonymous request (no decryptable session) is a no-op, so local-anonymous
// behavior is byte-identical.
func (b *sessionTokenBridge) wrap(next http.Handler) http.Handler {
	if b == nil || b.client == nil || b.store == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b.capture(r)
		next.ServeHTTP(w, r)
	})
}

func (b *sessionTokenBridge) capture(r *http.Request) {
	sess, err := b.client.GetSession(r)
	if err != nil || sess == nil {
		return
	}
	b.sync(sess.AccessToken, sess.RefreshToken, sess.Expiry)
}

// sync writes the session's token to the store, skipping the file I/O when the
// access token is unchanged since the last write. Split from capture so the
// dedup + save path is unit-testable without a real cookie session.
func (b *sessionTokenBridge) sync(accessToken, refreshToken string, expiry time.Time) {
	if accessToken == "" {
		return
	}
	if last, ok := b.last.Load().(string); ok && last == accessToken {
		return
	}
	_ = b.store.Save(&oauth2.Token{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		Expiry:       expiry,
	})
	b.last.Store(accessToken)
}

// actorMinter mints the token the connector presents from the login token:
// an actor token the issuer addresses to the coordinator's audience for the
// signed-in person. Returns an error when the issuer refuses or is away.
type actorMinter func(ctx context.Context, loginToken string) (string, error)

// coordinationTokenFunc returns a Token callback that loads the persisted
// login token (the same token.json the local board's sign-in writes),
// refreshes it when expired, and hands back an actor token minted from it
// for the coordinator. The login token itself is presented to the issuer
// only. Returns ("", false) when signed out or when nothing can be minted,
// so the connector stays idle rather than dial with the wrong credential.
func coordinationTokenFunc(ctx context.Context, store cli.TokenStore, oidcClient *oidc.Client, mint actorMinter) func() (string, bool) {
	return func() (string, bool) {
		tok, err := store.Load()
		if err != nil || tok == nil || tok.AccessToken == "" {
			return "", false
		}
		var login string
		switch {
		case tok.Valid():
			login = tok.AccessToken
		case tok.RefreshToken != "" && oidcClient != nil:
			nt, err := oidcClient.RefreshTokenContext(ctx, tok.RefreshToken)
			if err != nil || nt == nil || nt.AccessToken == "" {
				return "", false
			}
			_ = store.Save(nt)
			login = nt.AccessToken
		default:
			return "", false
		}
		if mint == nil {
			return "", false
		}
		actor, err := mint(ctx, login)
		if err != nil || actor == "" {
			return "", false
		}
		return actor, true
	}
}

// coordinationMinter mints for the coordinator's audience through the
// library, which reuses a token per login token until shortly before it
// expires, so a connector that asks on every dial pays one mint per lifetime.
func coordinationMinter(oidcClient *oidc.Client, audience string) actorMinter {
	return func(ctx context.Context, loginToken string) (string, error) {
		tok, _, err := oidcClient.ActorToken(ctx, &oidc.Session{AccessToken: loginToken}, audience)
		return tok, err
	}
}
