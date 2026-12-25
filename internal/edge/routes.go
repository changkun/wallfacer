// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"latere.ai/x/pkg/authkit/jwt"
	"latere.ai/x/pkg/authkit/oidc"
	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/auth/latere"
	"latere.ai/x/wallfacer/internal/failure"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/webserver"
)

// IndexViewData carries server-injected runtime config for the Vue SPA's
// index.html (delivered via the window.__WALLFACER__ script tag).
type IndexViewData struct {
	ServerAPIKey string
	Version      string // of this program, empty in a development build
}

// BuildMux returns the routes of `wallfacer run`: the ones of the contract, the
// console, and those that are no part of the API the console uses.
func BuildMux(h *handler.Handler, reg *metrics.Registry, indexData IndexViewData, docsFS, vueDist fs.FS) *http.ServeMux {
	mux := http.NewServeMux()
	failure.MountUnknown(mux)
	mountConsole(mux, vueDist, indexData)
	mountContract(mux, h, endpoints(h, mux, handler.NewDocs(docsFS)))
	mountArtifacts(mux, h)
	mountSandboxProxy(mux)
	mountMetrics(mux, reg)
	return mux
}

// mountConsole mounts the console, if the binary holds a build of it.
func mountConsole(mux *http.ServeMux, vueDist fs.FS, data IndexViewData) {
	if vueDist == nil {
		return
	}
	if err := webserver.Mount(mux, vueDist, consolePage(data)); err != nil {
		logger.Main.Warn("the console is not served; run 'cd frontend && bun run build'", "error", err)
	}
}

// mountContract mounts every route of the contract with its endpoint. It
// panics on a route without an endpoint, on an endpoint without a route, and on a
// route about a workspace that is not answered by its board, which would show the
// workspace to everybody. None of them gets past the first test or start.
func mountContract(mux *http.ServeMux, h *handler.Handler, table map[string]endpoint) {
	for _, route := range apicontract.Routes {
		e, ok := table[route.Name]
		if !ok {
			panic(fmt.Sprintf("edge: the route %s (%s) has no endpoint", route.Name, route.FullPattern()))
		}
		if about := strings.HasPrefix(route.Pattern, apicontract.InWorkspace); about != (e.board != nil) || about == (e.serve != nil) {
			panic(fmt.Sprintf("edge: the route %s (%s) has to be answered by a board exactly when it is about a workspace", route.Name, route.FullPattern()))
		}
		mux.Handle(route.FullPattern(), e.guarded(h))
		delete(table, route.Name)
	}
	for name := range table {
		panic(fmt.Sprintf("edge: the endpoint %s has no route", name))
	}
}

// mountArtifacts mounts the files that the page Artifacts shows. They are not in
// the contract, whose routes need the server key: the ticket in the address
// opens them, which the console gets with the list. The path is singular, so it
// never collides with the console page at /artifacts.
func mountArtifacts(mux *http.ServeMux, h *handler.Handler) {
	mux.HandleFunc("GET /artifact/{ticket}/{path...}", h.ServeArtifact)
}

// mountSandboxProxy mounts the proxy through which a sandbox reaches the model
// providers. The caller is the credential sidecar of the sandbox and not the
// console, so the routes are not in the contract. They answer 503 unless
// SANDBOX_PROXY_* configures them, and reject every request when
// SANDBOX_PROXY_AUTH_URL, against which the callers are checked, is missing.
func mountSandboxProxy(mux *http.ServeMux) {
	var callers *jwt.Validator
	if u := os.Getenv("SANDBOX_PROXY_AUTH_URL"); u != "" {
		callers = latere.BuildValidator(
			oidc.Config{AuthURL: u},
			os.Getenv("SANDBOX_PROXY_AUTH_JWKS_URL"),
			os.Getenv("SANDBOX_PROXY_AUTH_ISSUER"),
			"",
		)
	}
	proxy := handler.NewSandboxProxy(handler.LoadSandboxProxyConfig(), callers)
	// A pattern without a method conflicts with the "GET /" of the console. The
	// proxy itself decides which method and path it forwards.
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		mux.HandleFunc(method+" /internal/sandbox-proxy/llm/anthropic/", proxy.LLMAnthropic)
		mux.HandleFunc(method+" /internal/sandbox-proxy/llm/openai/", proxy.LLMOpenAI)
	}
}

// mountMetrics mounts the Prometheus endpoint. It is not in the contract, whose
// routes need the server key, which a scraper cannot present.
func mountMetrics(mux *http.ServeMux, reg *metrics.Registry) {
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		reg.WritePrometheus(w)
	})
}
