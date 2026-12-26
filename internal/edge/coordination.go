// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/oauth2"
	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/workspace"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// coordinationGate holds the runtime opt-in switch. It is the data-boundary
// gate: while it is closed, the connector dials nothing and emits
// nothing. The settings UI flips it without restarting the connector, which
// re-reads it every cycle. The choice persists to a flag file so it survives a
// restart.
type coordinationGate struct {
	optedIn atomic.Bool
	path    string // persistence file; empty disables persistence
	servers commentServers

	// connected and authRejected report live state for the status surface, set once
	// the connector exists. Nil-safe: without one both are false.
	connected    func() bool
	authRejected func() bool
}

// HasServer reports whether there is a comment server to connect to.
func (g *coordinationGate) HasServer() bool { return g.servers.any() }

// Joined returns the server that this computer has joined, and false when
// comments go by a sign-in at latere.ai or nowhere.
func (g *coordinationGate) Joined() (joining.Membership, bool) { return g.servers.membership() }

func (g *coordinationGate) OptedIn() bool { return g.optedIn.Load() }

// Connected reports whether the outbound WebSocket to the coordinator is live.
func (g *coordinationGate) Connected() bool { return g.connected != nil && g.connected() }

// SignedIn reports whether a usable token exists for the coordination connection.
func (g *coordinationGate) SignedIn() bool { _, ok := g.servers.access(); return ok }

// AuthRejected reports whether the coordinator is rejecting the token (401/403)
// rather than the connection still being established.
func (g *coordinationGate) AuthRejected() bool { return g.authRejected != nil && g.authRejected() }

// SetOptedIn flips the gate and persists the choice. Persistence failure is
// logged, not fatal: the in-memory state still governs the connector.
func (g *coordinationGate) SetOptedIn(v bool) {
	g.optedIn.Store(v)
	if g.path == "" {
		return
	}
	data := []byte("0")
	if v {
		data = []byte("1")
	}
	if err := os.WriteFile(g.path, data, 0o600); err != nil {
		logger.Main.Warn("coordination: persist opt-in failed", "err", err)
	}
}

// loadOptIn seeds the gate: a persisted in-app choice wins if present, else the
// server-side default. The default is ON for a signed-in instance (a deliberate
// product decision: collaboration on by default once signed in), overridable to
// off with configured, the value of WALLFACER_COORDINATION, or the in-app toggle. The connection still
// requires sign-in, so an anonymous instance phones home nothing regardless
// (the data-boundary floor that remains).
func loadOptIn(path, configured string) bool {
	if b, err := os.ReadFile(path); err == nil {
		return strings.TrimSpace(string(b)) == "1"
	}
	return coordinationDefault(configured)
}

// startCoordination connects the instance to the coordinator, over which people
// share spec comments. It returns the gate so the settings layer can toggle
// opt-in. The connector always runs, and dials nothing unless there is a server
// with a login and the user has not opted out: any of these can come while the
// program runs. loop runs what works until ctx ends.
func startCoordination(ctx context.Context, loop func(func(context.Context)), h *handler.Handler, configDir, envFile, version string, wsMgr *workspace.Manager, a account, settings serverSettings) *coordinationGate {
	relay := handler.NewCommentRelay()
	h.SetCommentRelay(relay)
	gate := &coordinationGate{
		path: filepath.Join(configDir, "coordination-opt-in"),
		servers: commentServers{
			joined:     &joinedServer{kept: joining.In(envFile)},
			configured: settings.lookup("WALLFACER_COORDINATION_URL"),
			latere:     latereToken(ctx, a),
		},
	}
	gate.optedIn.Store(loadOptIn(gate.path, settings.lookup("WALLFACER_COORDINATION")))

	instanceID, err := coordinator.LoadOrCreateInstanceID(configDir)
	if err != nil {
		logger.Main.Warn("coordination: instance id unavailable; connector disabled", "err", err)
		return gate
	}
	begun := make(chan struct{}, 1)
	var connector *client.Connector
	connector = client.NewConnector(client.Config{
		Access:   gate.servers.access,
		OptedIn:  gate.OptedIn,
		Manifest: coordinationManifestFunc(instanceID, version, wsMgr),
		// Coordinator pushes flow into the relay (cache + browser SSE), browser ops
		// flow up via the connector's Send.
		OnInbound: func(frame []byte) {
			relay.HandleInbound(frame)
			hearRemark(ctx, h, connector.Send, frame)
		},
		Forget: relay.Forget,
		OnConnect: func() {
			select {
			case begun <- struct{}{}:
			default: // the one before is not noticed yet, and counts for both
			}
		},
		Logger: logger.Main,
	})
	gate.connected = connector.Connected
	gate.authRejected = connector.AuthRejected
	// Translate "no live connection" into the handler's transient-unavailable
	// error so a browser op while disconnected surfaces as 503 (retry), not a
	// 502 bad-gateway.
	relay.SetSendUp(func(ev speccomment.Event) error {
		err := connector.Send(ev)
		if errors.Is(err, client.ErrNotConnected) {
			return handler.ErrCoordinatorUnavailable
		}
		return err
	})
	h.SetTeam(ctx, teamOver(gate, connector, begun))
	loop(connector.Run)
	loop(func(ctx context.Context) { announceWorkspaceChanges(ctx, wsMgr, connector) })
	return gate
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

// announceWorkspaceChanges sends the coordinator a new manifest whenever the
// open workspaces or their folders change, until ctx ends.
func announceWorkspaceChanges(ctx context.Context, wsMgr *workspace.Manager, connector *client.Connector) {
	id, changes := wsMgr.Subscribe()
	defer wsMgr.Unsubscribe(id)
	for {
		select {
		case <-ctx.Done():
			return
		case <-changes:
			connector.Announce()
		}
	}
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

// coordinationManifestFunc builds the registration manifest from the instance's
// open workspaces. Each workspace path's git origin is resolved
// client-side and normalized to the canonical host/owner/repo cross-machine
// join key; local folder paths never leave the machine. A folder with no remote
// contributes no repo identity and never joins org collaboration.
func coordinationManifestFunc(instanceID, version string, wsMgr *workspace.Manager) func() coordinator.Manifest {
	caps := []string{"comments"}
	return func() coordinator.Manifest {
		var refs []coordinator.WorkspaceRef
		seen := make(map[string]bool)
		if wsMgr != nil {
			for _, snap := range wsMgr.Opened() {
				for _, path := range snap.Workspaces {
					remote := coordinator.RepoKey(path)
					if remote == "" || seen[remote] {
						continue
					}
					seen[remote] = true
					refs = append(refs, coordinator.WorkspaceRef{Remote: remote})
				}
			}
		}
		return coordinator.NewManifest(instanceID, version, refs, caps)
	}
}

// coordinationDefault reads the server-side default for a signed-in instance.
// It defaults ON (deliberate product decision); a value of 0, false, off or no
// for WALLFACER_COORDINATION forces it off. The in-app toggle persists a per-instance
// override that wins (see loadOptIn). Anonymous instances never connect
// regardless, so this only governs signed-in instances with no explicit choice.
func coordinationDefault(configured string) bool {
	switch configured {
	case "0", "false", "FALSE", "no", "off":
		return false
	default:
		return true
	}
}
