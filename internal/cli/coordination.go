// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/oauth2"

	"latere.ai/x/pkg/authkit/cli"
	"latere.ai/x/pkg/authkit/oidc"

	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/coordinator/client"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/store/postgres"
	"latere.ai/x/wallfacer/internal/workspace"
)

// defaultCoordinationURL is the wallfacerd coordinator endpoint a local instance
// dials. Overridable with WALLFACER_COORDINATION_URL for staging or self-hosted
// deployments.
const defaultCoordinationURL = "wss://wf.latere.ai/api/coordination/ws"

// coordinationGate holds the runtime opt-in switch. It is the data-boundary
// gate: while closed (the default), the connector dials nothing and emits
// nothing. The settings UI flips it without restarting the connector, which
// re-reads it every cycle. The choice persists to a flag file so it survives a
// restart.
type coordinationGate struct {
	optedIn atomic.Bool
	path    string // persistence file; empty disables persistence

	// connected and signedIn report live state for the status surface, set once
	// the connector exists. Nil-safe: a disabled connector reports false for both.
	connected    func() bool
	signedIn     func() bool
	authRejected func() bool
}

func (g *coordinationGate) OptedIn() bool { return g.optedIn.Load() }

// Connected reports whether the outbound WebSocket to the coordinator is live.
func (g *coordinationGate) Connected() bool { return g.connected != nil && g.connected() }

// SignedIn reports whether a usable token exists for the coordination connection.
func (g *coordinationGate) SignedIn() bool { return g.signedIn != nil && g.signedIn() }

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
// off with WALLFACER_COORDINATION=0 or the in-app toggle. The connection still
// requires sign-in, so an anonymous instance phones home nothing regardless
// (the data-boundary floor that remains).
func loadOptIn(path string) bool {
	if b, err := os.ReadFile(path); err == nil {
		return strings.TrimSpace(string(b)) == "1"
	}
	return coordinationDefault()
}

// startCoordination connects the instance to the coordinator, over which people
// share spec comments. Nothing is dialed before there is a login and the user
// has not opted out.
func startCoordination(ctx context.Context, h *handler.Handler, configDir string, wsMgr *workspace.Manager, a account) {
	relay := handler.NewCommentRelay()
	h.SetCommentRelay(relay)
	h.SetCoordinationToggle(startCoordinationClient(ctx, configDir, wsMgr, relay, a.tokens,
		authConfigForRefresh{AuthURL: a.config.AuthURL, ClientID: a.config.ClientID, Audience: a.audience},
		logger.Main))
	if a.tokens == nil {
		return
	}
	// Signing out in the console clears the login of the whole machine. The
	// connector finds none and drops its connection, so nothing arrives while
	// signed out.
	h.SetCoordinationLogout(func() {
		if err := a.tokens.Clear(); err != nil {
			logger.Main.Warn("coordination: clear token on logout failed", "err", err)
		}
	})
}

// startCoordinationClient wires and runs the outbound coordination connector in
// a goroutine. It returns the gate so the settings layer can toggle opt-in. The
// connector self-gates on sign-in (a stored token) and opt-in, so calling this
// unconditionally is safe: nothing dials until both hold.
func startCoordinationClient(ctx context.Context, configDir string, wsMgr *workspace.Manager, relay *handler.CommentRelay, tokenStore cli.TokenStore, authCfg authConfigForRefresh, logger *slog.Logger) *coordinationGate {
	gate := &coordinationGate{path: filepath.Join(configDir, "coordination-opt-in")}
	gate.optedIn.Store(loadOptIn(gate.path))

	if tokenStore == nil {
		logger.Warn("coordination: token store unavailable; connector disabled")
		return gate
	}
	instanceID, err := coordinator.LoadOrCreateInstanceID(configDir)
	if err != nil {
		logger.Warn("coordination: instance id unavailable; connector disabled", "err", err)
		return gate
	}

	// oidcClient refreshes an expired access token using the stored refresh
	// token, so a long-running instance stays connected past token expiry.
	oidcClient := oidc.New(oidc.Config{AuthURL: authCfg.AuthURL, ClientID: authCfg.ClientID})

	url := os.Getenv("WALLFACER_COORDINATION_URL")
	if url == "" {
		url = defaultCoordinationURL
	}

	hostLabel, _ := os.Hostname()
	if hostLabel == "" {
		hostLabel = "wallfacer"
	}
	version := Version
	if version == "" {
		version = "dev"
	}

	tokenFunc := coordinationTokenFunc(ctx, tokenStore, oidcClient, coordinationMinter(oidcClient, authCfg.Audience))
	gate.signedIn = func() bool { _, ok := tokenFunc(); return ok }
	cfg := client.Config{
		URL:      url,
		Token:    tokenFunc,
		OptedIn:  gate.OptedIn,
		Manifest: coordinationManifestFunc(instanceID, hostLabel, version, wsMgr),
		Logger:   logger,
	}
	// Wire the comment relay to the connection: coordinator pushes flow into the
	// relay (cache + browser SSE), browser ops flow up via the connector's Send.
	if relay != nil {
		cfg.OnInbound = relay.HandleInbound
	}
	connector := client.NewConnector(cfg)
	gate.connected = connector.Connected
	gate.authRejected = connector.AuthRejected
	if relay != nil {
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
	}
	go connector.Run(ctx)
	go announceWorkspaceChanges(ctx, wsMgr, connector)
	return gate
}

// announceWorkspaceChanges sends the coordinator a new manifest whenever the
// open workspaces or their folders change, until ctx ends. The manifest is
// built from the manager's present state, so a notification the manager drops
// for a full channel loses nothing.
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

// authConfigForRefresh is the subset of auth config the connector needs to
// refresh the login token and to mint the token it presents. Declared
// locally so coordination.go does not import the auth package's full Config
// shape.
type authConfigForRefresh struct {
	AuthURL  string
	ClientID string
	// Audience is the coordinator's: the connector presents an actor token
	// minted for it, never the login token.
	Audience string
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
// currently active workspaces. Each workspace path's git origin is resolved
// client-side and normalized to the canonical host/owner/repo cross-machine
// join key; local folder paths never leave the machine. A folder with no remote
// contributes no repo identity and never joins org collaboration.
func coordinationManifestFunc(instanceID, hostLabel, version string, wsMgr *workspace.Manager) func() coordinator.Manifest {
	caps := []string{"comments"}
	return func() coordinator.Manifest {
		var refs []coordinator.WorkspaceRef
		seen := make(map[string]bool)
		if wsMgr != nil {
			for _, snap := range wsMgr.AllActiveSnapshots() {
				// LocalKey is the instance's own routing handle. Derive it from the
				// workspace's stable DataKey, not the folder paths: it must stay
				// constant when the workspace's folders are edited, and must never
				// carry raw local paths across the wire (the data boundary forbids
				// them). hashLocalKey keeps it an opaque digest. The coordinator
				// ignores it anyway; it joins on the canonical remote.
				localKey := hashLocalKey(snap.Key)
				for _, path := range snap.Workspaces {
					remote := coordinator.NormalizeRemoteURL(gitutil.WorkspaceStatus(path).RemoteURL)
					if remote == "" || seen[remote] {
						continue
					}
					seen[remote] = true
					refs = append(refs, coordinator.WorkspaceRef{Remote: remote, LocalKey: localKey})
				}
			}
		}
		return coordinator.NewManifest(instanceID, hostLabel, version, refs, caps)
	}
}

// servingDatabaseURL is the DSN the coordinator's pool opens: the pooler's
// endpoint in WALLFACER_DATABASE_POOL_URL when one is configured, the direct
// endpoint in WALLFACER_DATABASE_URL otherwise. Behind the pooler the pool
// size and not the replica count is this service's claim on the shared
// cluster. The fallback keeps a deployment whose Secret carries only
// WALLFACER_DATABASE_URL serving exactly as it did before the pooler existed.
//
// Migrations do not take this string. They hold a session-scoped advisory lock
// across statements, and a transaction-mode pooler reassigns the backend
// between transactions, so the migrator keeps the direct endpoint.
func servingDatabaseURL() string {
	if pooled := os.Getenv("WALLFACER_DATABASE_POOL_URL"); pooled != "" {
		return pooled
	}
	return os.Getenv("WALLFACER_DATABASE_URL")
}

// newCommentStore selects the coordinator's authoritative comment store. With
// WALLFACER_DATABASE_URL set it uses the durable Postgres store (the system of
// record for the cloud-authoritative comments); otherwise an in-memory store
// (single-replica dev, byte-identical for one process). A Postgres failure
// falls back to memory rather than taking the web server down, since comments
// are best-effort infrastructure.
//
// Any fallback to memory is logged at Error: an in-memory store loses comments
// on restart and shares nothing across replicas, so a misconfigured cloud
// coordinator must be loud, not silent. The unset-DSN path once reached prod
// unnoticed precisely because it logged nothing.
func newCommentStore(ctx context.Context, log *slog.Logger) coordinator.CommentStore {
	dsn := os.Getenv("WALLFACER_DATABASE_URL")
	var openErr error
	if dsn != "" {
		// The shared store owns the pool and runs migrations; the comment store
		// borrows the pool. The pool lives for the process, the same lifetime the
		// inline-schema store had. The pool opens the pooler's endpoint and the
		// migrator keeps the direct one it is given here.
		st, err := postgres.New(ctx, servingDatabaseURL(), dsn)
		if err == nil {
			log.Info("coordination: using Postgres comment store")
			return coordinator.NewPostgresCommentStore(st.Pool())
		}
		openErr = err
	}
	log.Error("coordination: spec comments NON-DURABLE (in-memory store)",
		"reason", commentStoreFallbackReason(dsn, openErr))
	return coordinator.NewMemCommentStore()
}

// commentStoreFallbackReason explains why the coordinator runs without a durable
// comment store, or "" when it has one. A non-empty result means spec comments
// are in-memory only: lost on restart and not shared across replicas.
func commentStoreFallbackReason(dsn string, openErr error) string {
	switch {
	case dsn == "":
		return "WALLFACER_DATABASE_URL unset: comments are in-memory only (lost on restart, not shared across replicas)"
	case openErr != nil:
		return "Postgres comment store unavailable, using in-memory: " + openErr.Error()
	default:
		return ""
	}
}

// hashLocalKey turns the path-bearing workspace.GroupKey into an opaque hex
// digest so no local filesystem path crosses the wire (the data boundary). The
// hash is stable per machine, which is all the instance's own routing needs.
func hashLocalKey(groupKey string) string {
	sum := sha256.Sum256([]byte(groupKey))
	return hex.EncodeToString(sum[:])
}

// coordinationDefault reads the server-side default for a signed-in instance.
// It defaults ON (deliberate product decision); WALLFACER_COORDINATION=0 (or
// false/off/no) forces it off. The in-app toggle persists a per-instance
// override that wins (see loadOptIn). Anonymous instances never connect
// regardless, so this only governs signed-in instances with no explicit choice.
func coordinationDefault() bool {
	switch os.Getenv("WALLFACER_COORDINATION") {
	case "0", "false", "FALSE", "no", "off":
		return false
	default:
		return true
	}
}
