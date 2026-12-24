// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"encoding/json/v2"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"
	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/httpjson"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/auth"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/webserver"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// IndexViewData carries server-injected runtime config for the Vue SPA's
// index.html (delivered via the window.__WALLFACER__ script tag).
type IndexViewData struct {
	ServerAPIKey string
}

// BuildMux constructs the HTTP request router.
//
// All API routes are registered from apicontract.Routes (the single source of
// truth). The handlers map below pairs each route Name with its http.HandlerFunc,
// applying per-route middleware (e.g. UUID parsing via withID) at map
// construction time. A startup panic is triggered if a route in the contract
// has no corresponding handler entry, preventing silent drift.
func BuildMux(h *handler.Handler, reg *metrics.Registry, indexData IndexViewData, docsFS, vueDist fs.FS, cloudMode bool) *http.ServeMux {
	mux := http.NewServeMux()

	handler.MountUnknownAPI(mux)
	if vueDist != nil {
		if err := webserver.Mount(mux, vueDist, consolePage(indexData.ServerAPIKey, cloudMode)); err != nil {
			logger.Main.Warn("the console is not served; run 'cd frontend && bun run build'", "error", err)
		}
	}

	// Docs API — list and serve embedded documentation.
	//
	// Guide reading order is derived from docs/guide/usage.md: the server
	// parses markdown links of the form [Title](file.md) under numbered
	// "### N." headings in the "Reading Order" section. This keeps the
	// order in a single place (the index doc) rather than hardcoded here.
	// parseReadingOrder extracts an ordered list of .md filenames from
	// the "## Reading Order" section of an index document. Each link of
	// the form [Title](file.md) under a numbered ### heading is collected
	// in order. This is used for both guide and internals indexes.
	type readingEntry struct {
		name    string
		section string // nearest preceding "### " heading; "" if none
	}
	parseReadingOrder := func(path string) []readingEntry {
		var order []readingEntry
		indexData, err := fs.ReadFile(docsFS, path)
		if err != nil {
			return order
		}
		inReadingOrder := false
		section := ""
		for line := range strings.SplitSeq(string(indexData), "\n") {
			trimmed := strings.TrimSpace(line)
			// Enter the reading order section.
			if trimmed == "## Reading Order" {
				inReadingOrder = true
				continue
			}
			// Exit on next ## heading.
			if inReadingOrder && strings.HasPrefix(trimmed, "## ") && trimmed != "## Reading Order" {
				break
			}
			if !inReadingOrder {
				continue
			}
			// A "### " heading opens a sidebar section.
			if s, ok := strings.CutPrefix(trimmed, "### "); ok {
				section = strings.TrimSpace(s)
				continue
			}
			// Match markdown links like [Title](file.md), optionally a "- " bullet.
			if _, after, ok := strings.Cut(trimmed, "]("); ok {
				if target, _, ok := strings.Cut(after, ")"); ok {
					// Only .md files in the same directory (no path separators).
					if strings.HasSuffix(target, ".md") && !strings.Contains(target, "/") {
						name := strings.TrimSuffix(target, ".md")
						order = append(order, readingEntry{name: name, section: section})
					}
				}
			}
		}
		return order
	}
	guideOrder := parseReadingOrder("docs/guide/usage.md")
	internalsOrder := parseReadingOrder("docs/internals/internals.md")
	mux.HandleFunc("GET /api/docs", func(w http.ResponseWriter, _ *http.Request) {
		type docEntry struct {
			Slug     string `json:"slug"`
			Title    string `json:"title"`
			Category string `json:"category"`
			Section  string `json:"section,omitempty"` // sidebar sub-group within a category
			Order    int    `json:"order"`             // 1-based reading order; 0 = unordered
		}

		// Helper: read title from first "# " line in a markdown file.
		readTitle := func(path, fallback string) string {
			data, _ := fs.ReadFile(docsFS, path)
			for _, line := range strings.SplitN(string(data), "\n", 10) {
				if title, ok := strings.CutPrefix(line, "# "); ok {
					return title
				}
			}
			return fallback
		}

		var entries []docEntry

		// Guide: emit usage.md (the index page) first, then the
		// defined reading order, then any remaining guide files.
		firstSection := ""
		if len(guideOrder) > 0 {
			firstSection = guideOrder[0].section
		}
		if title := readTitle("docs/guide/usage.md", "User Manual"); true {
			entries = append(entries, docEntry{Slug: "guide/usage", Title: title, Category: "guide", Section: firstSection})
		}
		ordered := make(map[string]bool, len(guideOrder)+1)
		ordered["usage"] = true
		seq := 0
		for _, e := range guideOrder {
			ordered[e.name] = true
			path := "docs/guide/" + e.name + ".md"
			if _, err := fs.ReadFile(docsFS, path); err != nil {
				continue
			}
			seq++
			slug := "guide/" + e.name
			title := readTitle(path, e.name)
			entries = append(entries, docEntry{Slug: slug, Title: title, Category: "guide", Section: e.section, Order: seq})
		}
		// Append any guide docs not in the explicit order.
		if dir, err := fs.ReadDir(docsFS, "docs/guide"); err == nil {
			for _, f := range dir {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
					continue
				}
				name := strings.TrimSuffix(f.Name(), ".md")
				if ordered[name] {
					continue
				}
				slug := "guide/" + name
				title := readTitle("docs/guide/"+f.Name(), name)
				entries = append(entries, docEntry{Slug: slug, Title: title, Category: "guide", Order: 0})
			}
		}

		// Internals: emit internals.md (the index page) first, then
		// the defined reading order, then any remaining internals files.
		if title := readTitle("docs/internals/internals.md", "Technical Internals"); true {
			entries = append(entries, docEntry{Slug: "internals/internals", Title: title, Category: "internals"})
		}
		intOrdered := make(map[string]bool, len(internalsOrder)+1)
		intOrdered["internals"] = true
		intSeq := 0
		for _, e := range internalsOrder {
			intOrdered[e.name] = true
			path := "docs/internals/" + e.name + ".md"
			if _, err := fs.ReadFile(docsFS, path); err != nil {
				continue
			}
			intSeq++
			slug := "internals/" + e.name
			title := readTitle(path, e.name)
			entries = append(entries, docEntry{Slug: slug, Title: title, Category: "internals", Order: intSeq})
		}
		// Append any internals docs not in the explicit order.
		if dir, err := fs.ReadDir(docsFS, "docs/internals"); err == nil {
			for _, f := range dir {
				if f.IsDir() || !strings.HasSuffix(f.Name(), ".md") {
					continue
				}
				name := strings.TrimSuffix(f.Name(), ".md")
				if intOrdered[name] {
					continue
				}
				slug := "internals/" + name
				title := readTitle("docs/internals/"+f.Name(), name)
				entries = append(entries, docEntry{Slug: slug, Title: title, Category: "internals", Order: 0})
			}
		}

		w.Header().Set("Content-Type", "application/json")
		if err := json.MarshalWrite(w, entries, jsonopt.Write); err != nil {
			logger.Main.Debug("docs list response write failed", "error", err)
		}
	})
	mux.HandleFunc("GET /api/docs/{slug...}", func(w http.ResponseWriter, r *http.Request) {
		slug := r.PathValue("slug")
		// Prevent path traversal.
		if strings.Contains(slug, "..") {
			http.Error(w, "invalid path", http.StatusBadRequest)
			return
		}
		data, err := fs.ReadFile(docsFS, "docs/"+slug+".md")
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		if _, err := w.Write(data); err != nil {
			logger.Main.Debug("docs content response write failed", "error", err)
		}
	})

	// Docs assets — serve embedded images referenced by guide markdown, e.g.
	// ![](images/board.png). The client rewrites a doc-relative src to
	// /api/docs-asset/<category>/<path>; only whitelisted image extensions are
	// served, so this cannot leak markdown or other embedded files.
	serveDocAsset := func(w http.ResponseWriter, r *http.Request) {
		p := r.PathValue("path")
		if strings.Contains(p, "..") {
			http.Error(w, "invalid path", http.StatusBadRequest)
			return
		}
		ctype := docAssetContentType(p)
		if ctype == "" {
			http.Error(w, "unsupported asset type", http.StatusBadRequest)
			return
		}
		data, err := fs.ReadFile(docsFS, "docs/"+p)
		if err != nil {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", ctype)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		if _, err := w.Write(data); err != nil {
			logger.Main.Debug("docs asset response write failed", "error", err)
		}
	}

	// Docs full-text search — scans the embedded markdown body (not just
	// titles) so the command palette can find docs by content.
	mux.HandleFunc("GET /api/docs-search", func(w http.ResponseWriter, r *http.Request) {
		hits := searchDocs(docsFS, r.URL.Query().Get("q"), 20)
		if hits == nil {
			hits = []DocSearchHit{}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.MarshalWrite(w, hits, jsonopt.Write); err != nil {
			logger.Main.Debug("docs search response write failed", "error", err)
		}
	})

	// withID wraps a handler that needs a parsed task UUID from the {id} path
	// segment, converting the UUID-accepting signature to http.HandlerFunc.
	// Delegates parsing + error response to internal/pkg/httpjson.PathUUID so
	// the parse contract matches every other {name}-keyed route.
	withID := func(fn func(http.ResponseWriter, *http.Request, uuid.UUID)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id, ok := httpjson.PathUUID(w, r, "id")
			if !ok {
				return
			}
			fn(w, r, id)
		}
	}

	// handlers maps each Route.Name from apicontract.Routes to its handler.
	// All per-route middleware (UUID parsing, extra path values) is applied here
	// so the registration loop below stays trivial.
	//
	// adminOnly wraps a handler so cloud deployments require the superadmin
	// claim; in local mode it is identity. Cloud mode is detected by whether
	// the Handler has an OIDC client wired (h.HasAuth()) — the same signal
	// used elsewhere to decide whether cloud surfaces render.
	adminOnly := func(next http.HandlerFunc) http.HandlerFunc {
		if !h.HasAuth() {
			return next // local mode: no claims path exists; pass through
		}
		wrapped := auth.RequireSuperadmin(next)
		return wrapped.ServeHTTP
	}

	handlers := map[string]http.HandlerFunc{
		// Admin operations.
		"RebuildIndex": adminOnly(h.RebuildIndex),

		// Debug & monitoring.
		"Health":            h.Health,
		"GetSpanStats":      h.GetSpanStats,
		"GetRuntimeStatus":  h.GetRuntimeStatus,
		"BoardManifest":     h.BoardManifest,
		"TaskBoardManifest": withID(h.TaskBoardManifest),

		// File listing.
		"GetFiles": h.GetFiles,

		// Server configuration.
		"GetConfig":         h.GetConfig,
		"UpdateConfig":      h.UpdateConfig,
		"BrowseWorkspaces":  h.BrowseWorkspaces,
		"PickFolder":        h.PickFolder,
		"MkdirWorkspace":    h.MkdirWorkspace,
		"RenameWorkspace":   h.RenameWorkspace,
		"ListWorkspaces":    h.ListWorkspaces,
		"CreateWorkspace":   h.CreateWorkspace,
		"UpdateWorkspace":   h.UpdateWorkspace,
		"DeleteWorkspace":   h.DeleteWorkspace,
		"ActivateWorkspace": h.ActivateWorkspace,

		// Spec tree.
		"GetSpecTree":               h.GetSpecTree,
		"SpecTreeStream":            h.SpecTreeStream,
		"GetGraph":                  h.GetGraph,
		"SpecTransition":            h.SpecTransition,
		"StaleCandidates":           h.StaleCandidates,
		"DismissAllStaleCandidates": h.DismissAllStaleCandidates,

		"ListSpecComments":      h.ListSpecComments,
		"SubmitSpecComment":     h.SubmitSpecComment,
		"StreamSpecComments":    h.StreamSpecComments,
		"GetCoordinationStatus": h.GetCoordinationStatus,
		"SetCoordinationOptIn":  h.SetCoordinationOptIn,

		// Agents catalog (read + user-authored CRUD).
		"ListAgents":  h.ListAgents,
		"GetAgent":    h.GetAgent,
		"CreateAgent": h.CreateAgent,
		"UpdateAgent": h.UpdateAgent,
		"DeleteAgent": h.DeleteAgent,

		// Flows catalog (read + user-authored CRUD).
		"ListFlows":  h.ListFlows,
		"GetFlow":    h.GetFlow,
		"CreateFlow": h.CreateFlow,
		"UpdateFlow": h.UpdateFlow,
		"DeleteFlow": h.DeleteFlow,

		// Routines.
		"ListRoutines":          h.ListRoutines,
		"CreateRoutine":         h.CreateRoutine,
		"UpdateRoutineSchedule": h.UpdateRoutineSchedule,
		"TriggerRoutine":        h.TriggerRoutine,

		"ListArtifacts":    h.ListArtifacts,
		"ServeArtifact":    h.ServeArtifact,
		"ServeDocAsset":    serveDocAsset,
		"HandleTerminalWS": h.HandleTerminalWS,

		// Agent session.
		"GetAgentSessionStatus": h.GetAgentSessionStatus,
		"StartAgentSession":     h.StartAgentSession,
		"StopAgentSession":      h.StopAgentSession,
		"GetAgentMessages":      h.GetAgentMessages,
		"SendAgentMessage":      h.SendAgentMessage,
		"ClearAgentMessages":    h.ClearAgentMessages,
		"StreamAgentMessages":   h.StreamAgentMessages,
		"InterruptAgentMessage": h.InterruptAgentMessage,
		"UndoPlanningRound":     h.UndoPlanningRound,
		"GetAgentCommands":      h.GetAgentCommands,
		"UpdateTaskPromptTool":  h.UpdateTaskPromptTool,

		// Agent sessions.
		"ListAgentSessions":  h.ListAgentSessions,
		"CreateAgentSession": h.CreateAgentSession,
		"PatchAgentSession":  h.PatchAgentSession,
		"DeleteAgentSession": h.DeleteAgentSession,

		// Environment configuration.
		"GetEnvConfig":    h.GetEnvConfig,
		"UpdateEnvConfig": h.UpdateEnvConfig,
		"TestSandbox":     h.TestSandbox,

		// System prompt templates.
		"ListSystemPrompts":  h.ListSystemPrompts,
		"GetSystemPrompt":    h.GetSystemPrompt,
		"UpdateSystemPrompt": h.UpdateSystemPrompt,
		"DeleteSystemPrompt": h.DeleteSystemPrompt,

		// Whiteboard.
		"GetWhiteboard": http.HandlerFunc(h.GetWhiteboard),
		"PutWhiteboard": http.HandlerFunc(h.PutWhiteboard),

		// File explorer.
		"ExplorerTree":        h.ExplorerTree,
		"ExplorerStream":      h.ExplorerStream,
		"ExplorerReadFile":    h.ExplorerReadFile,
		"ExplorerWriteFile":   h.ExplorerWriteFile,
		"ExplorerFileStream":  h.ExplorerFileStream,
		"ExplorerTaskPrompts": h.ExplorerTaskPrompts,

		// Git workspace operations.
		"GitStatus":        h.GitStatus,
		"GitStatusStream":  h.GitStatusStream,
		"GitPush":          h.GitPush,
		"GitSyncWorkspace": h.GitSyncWorkspace,
		"GitRebaseOnMain":  h.GitRebaseOnMain,
		"GitBranches":      h.GitBranches,
		"GitCheckout":      h.GitCheckout,
		"GitCreateBranch":  h.GitCreateBranch,
		"OpenFolder":       h.OpenFolder,

		// Usage & statistics.
		"GetUsageStats": h.GetUsageStats,
		"GetStats":      h.GetStats,

		// Task collection (no {id}).
		"ListTasks":                h.ListTasks,
		"StreamTasks":              h.StreamTasks,
		"CreateTask":               h.CreateTask,
		"BatchCreateTasks":         h.BatchCreateTasks,
		"GenerateMissingTitles":    h.GenerateMissingTitles,
		"GenerateMissingOversight": h.GenerateMissingOversight,
		"SearchTasks":              h.SearchTasks,
		"ArchiveAllDone":           h.ArchiveAllDone,
		"ListSummaries":            h.ListSummaries,
		"ListDeletedTasks":         h.ListDeletedTasks,

		// Task instance operations (UUID extracted via withID).
		"UpdateTask":       withID(h.UpdateTask),
		"DeleteTask":       withID(h.DeleteTask),
		"GetEvents":        withID(h.GetEvents),
		"SubmitFeedback":   withID(h.SubmitFeedback),
		"CompleteTask":     withID(h.CompleteTask),
		"ResumeTask":       withID(h.ResumeTask),
		"SyncTask":         withID(h.SyncTask),
		"TestTask":         withID(h.TestTask),
		"ReviewTask":       withID(h.ReviewTask),
		"ReviewTranscript": withID(h.ReviewTranscript),
		"TaskTrace":        withID(h.TaskTrace),

		"TaskCommits":   withID(h.TaskCommits),
		"TaskDiff":      withID(h.TaskDiff),
		"TaskPRStatus":  withID(h.TaskPRStatus),
		"CreateTaskPR":  withID(h.CreateTaskPR),
		"TaskPRComment": withID(h.TaskPRComment),
		"StreamLogs":    withID(h.StreamLogs),
		"GetTurnUsage":  withID(h.GetTurnUsage),

		// ServeOutput needs both {id} (UUID) and {filename} path values.
		"ServeOutput": func(w http.ResponseWriter, r *http.Request) {
			id, err := uuid.Parse(r.PathValue("id"))
			if err != nil {
				http.Error(w, "invalid task id", http.StatusBadRequest)
				return
			}
			h.ServeOutput(w, r, id, r.PathValue("filename"))
		},

		// Task span / oversight analytics.
		"GetTaskSpans": withID(h.GetTaskSpans),
		"GetOversight": withID(h.GetOversight),

		// OAuth authentication
		"StartOAuth":  http.HandlerFunc(h.StartOAuth),
		"OAuthStatus": http.HandlerFunc(h.OAuthStatus),
		"CancelOAuth": http.HandlerFunc(h.CancelOAuth),

		// Latere.ai sign-in (cloud mode). Always mounted; handlers self-gate
		// to 503/204 when the auth provider is not configured.
		"Login":        http.HandlerFunc(h.Login),
		"Callback":     http.HandlerFunc(h.Callback),
		"Logout":       http.HandlerFunc(h.Logout),
		"LogoutNotify": http.HandlerFunc(h.LogoutNotify),
		"AuthMe":       http.HandlerFunc(h.AuthMe),
		"AuthOrgs":     http.HandlerFunc(h.AuthOrgs),
		"PatchAuthMe":  http.HandlerFunc(h.PatchAuthMe),
		"SwitchOrg":    http.HandlerFunc(h.SwitchOrg),

		// Local-mode RFC 8628 device-code sign-in. The local SPA's prompt
		// drives the flow over these three routes; the resulting token is
		// stored at <UserConfigDir>/latere/token.json so it is shared with
		// the `latere` CLI and the `wallfacer auth login` terminal command.
		// Nil-safe: each proxy answers 503 when device auth is unconfigured,
		// so the SPA sees "not available" rather than a 404.
		"AuthDeviceStart":  http.HandlerFunc(h.AuthDeviceStart),
		"AuthDevicePoll":   http.HandlerFunc(h.AuthDevicePoll),
		"AuthDeviceCancel": http.HandlerFunc(h.AuthDeviceCancel),

		// GitHub integration auth surface (spec: github-integration #1).
		"GitHubAuthStatus":     http.HandlerFunc(h.GitHubAuthStatus),
		"GitHubAuthConnect":    http.HandlerFunc(h.GitHubAuthConnect),
		"GitHubAuthDisconnect": http.HandlerFunc(h.GitHubAuthDisconnect),
		"GitHubCreatePull":     http.HandlerFunc(h.GitHubCreatePull),
		"GitHubCreateComment":  http.HandlerFunc(h.GitHubCreateComment),
	}

	// bodyLimits restricts request body size for write endpoints. Routes
	// not listed here have no MaxBytesReader applied (e.g. GET, SSE, WebSocket).
	bodyLimits := map[string]int64{
		// Server configuration.
		"UpdateConfig": handler.BodyLimitDefault,

		// Spec tree.
		"SpecTransition": handler.BodyLimitDefault,

		// Spec comments.
		"SubmitSpecComment": handler.BodyLimitDefault,

		// Routines.
		"CreateRoutine":         handler.BodyLimitDefault,
		"UpdateRoutineSchedule": handler.BodyLimitDefault,
		"TriggerRoutine":        handler.BodyLimitDefault,

		// Agent session.
		"StartAgentSession":     handler.BodyLimitDefault,
		"SendAgentMessage":      handler.BodyLimitDefault,
		"InterruptAgentMessage": handler.BodyLimitDefault,
		"UndoPlanningRound":     handler.BodyLimitDefault,

		// Agent sessions.
		"CreateAgentSession": handler.BodyLimitDefault,
		"PatchAgentSession":  handler.BodyLimitDefault,

		// Environment configuration.
		"UpdateEnvConfig": handler.BodyLimitDefault,
		"TestSandbox":     handler.BodyLimitDefault,

		// System prompt templates.
		"UpdateSystemPrompt": handler.BodyLimitDefault,

		// Whiteboard scene (allows embedded images, so larger than default).
		"PutWhiteboard": handler.BodyLimitWhiteboard,

		// Workspace browser.
		"MkdirWorkspace":  handler.BodyLimitDefault,
		"RenameWorkspace": handler.BodyLimitDefault,

		// Git workspace operations.
		"GitPush":          handler.BodyLimitDefault,
		"GitSyncWorkspace": handler.BodyLimitDefault,
		"GitRebaseOnMain":  handler.BodyLimitDefault,
		"GitCheckout":      handler.BodyLimitDefault,
		"GitCreateBranch":  handler.BodyLimitDefault,
		"OpenFolder":       handler.BodyLimitDefault,

		// Task collection.
		"CreateTask":               handler.BodyLimitDefault,
		"BatchCreateTasks":         handler.BodyLimitDefault,
		"GenerateMissingTitles":    handler.BodyLimitDefault,
		"GenerateMissingOversight": handler.BodyLimitDefault,
		"ArchiveAllDone":           handler.BodyLimitDefault,

		// Task instance operations.
		"UpdateTask":     handler.BodyLimitDefault,
		"DeleteTask":     handler.BodyLimitDefault,
		"SubmitFeedback": handler.BodyLimitFeedback,
		"CompleteTask":   handler.BodyLimitDefault,
		"ResumeTask":     handler.BodyLimitDefault,
		"TestTask":       handler.BodyLimitDefault,
		"ReviewTask":     handler.BodyLimitDefault,
	}

	// Register all routes from the contract. A missing handler entry panics at
	// startup, making it impossible to deploy with a route in the contract but
	// no handler wired up.
	for _, route := range apicontract.Routes {
		fn, ok := handlers[route.Name]
		if !ok {
			panic(fmt.Sprintf("buildMux: no handler registered for contract route %q (%s %s)",
				route.Name, route.Method, route.Pattern))
		}
		var registered http.Handler = fn
		if limit, ok := bodyLimits[route.Name]; ok {
			registered = handler.MaxBytesMiddleware(limit)(registered)
		}
		if requiresStore(route.Name) {
			registered = h.RequireStoreMiddleware(registered)
		}
		if requiresPrincipal(route.Name, cloudMode) {
			registered = h.RequirePrincipalMiddleware(registered)
		}
		mux.Handle(route.FullPattern(), registered)
	}

	// Sandbox trust-plane proxy. Not in apicontract because these
	// are server-to-server calls the sandbox credential sidecar
	// makes, not part of the browser client contract. Handlers 503
	// when SandboxProxyConfig.Enabled is false (local / no
	// credentials configured), so it's safe to wire them
	// unconditionally.
	//
	// The JWT validator is built from SANDBOX_PROXY_AUTH_URL (= the
	// auth service's base URL). If unset, the trust-plane endpoints
	// fail closed: an enabled proxy without a validator rejects every
	// request, so a deployment that sets the SANDBOX_PROXY_*
	// credentials must set the auth URL too.
	var sandboxProxyValidator *jwt.Validator
	if u := os.Getenv("SANDBOX_PROXY_AUTH_URL"); u != "" {
		sandboxProxyValidator = auth.BuildValidator(
			oidc.Config{AuthURL: u},
			os.Getenv("SANDBOX_PROXY_AUTH_JWKS_URL"),
			os.Getenv("SANDBOX_PROXY_AUTH_ISSUER"),
			"",
		)
	}
	sandboxProxy := handler.NewSandboxProxy(
		handler.LoadSandboxProxyConfig(), sandboxProxyValidator)
	// One pattern per method the allowlist admits (GET /v1/models sits next
	// to the POST endpoints). A method-less pattern would conflict with the
	// SPA's "GET /" in ServeMux; the proxy pins method+path itself.
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		mux.HandleFunc(method+" /internal/sandbox-proxy/llm/anthropic/", sandboxProxy.LLMAnthropic)
		mux.HandleFunc(method+" /internal/sandbox-proxy/llm/openai/", sandboxProxy.LLMOpenAI)
	}

	// Prometheus metrics endpoint (not an API route; excluded from the contract).
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		reg.WritePrometheus(w)
	})

	return mux
}

// requiresStore returns true for route names that need an active workspace
// store. Routes that operate without a store (configuration, env settings,
// workspace browsing, git status) return false so the RequireStoreMiddleware
// is not applied and requests succeed even before workspaces are configured.
func requiresStore(name string) bool {
	switch name {
	case "GetConfig", "UpdateConfig", "BrowseWorkspaces", "PickFolder", "MkdirWorkspace", "RenameWorkspace", "GetEnvConfig", "UpdateEnvConfig", "TestSandbox", "GitStatus", "GitStatusStream",
		// Workspace management works before any workspace is open (the picker
		// needs to list/create/activate without an active store).
		"ListWorkspaces", "CreateWorkspace", "UpdateWorkspace", "DeleteWorkspace", "ActivateWorkspace",
		// Without a workspace there are no artifacts, and the docs are embedded.
		"ListArtifacts", "ServeArtifact", "ServeDocAsset",
		// The terminal opens in the temporary directory when no workspace is open.
		"HandleTerminalWS":
		return false
	default:
		return true
	}
}

// requiresPrincipal reports whether a route needs a signed-in caller where
// sign-in is configured, which it is by default in a local run as well.
//
// The spec comments need one everywhere: they serve what other people wrote,
// from a relay that holds it whoever asks, so the console hiding them is not
// enough. Feedback to a waiting agent needs one in cloud mode only. A local run
// belongs to its one user, who can create and start tasks without an account
// and must be able to answer them.
func requiresPrincipal(name string, cloudMode bool) bool {
	switch name {
	case "ListSpecComments", "SubmitSpecComment", "StreamSpecComments":
		return true
	case "SubmitFeedback":
		return cloudMode
	default:
		return false
	}
}
