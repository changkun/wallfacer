// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/auth/latere"
	"latere.ai/x/wallfacer/internal/logger"
)

// withMiddleware wraps the routes in what every request passes, from the inside
// out in the order written here.
func withMiddleware(routes http.Handler, reg *metrics.Registry, settings serverSettings, a account, devices deviceRoutes, hostPort string) http.Handler {
	next := requireKey(settings.ServerAPIKey, devices.admit)(routes)
	// The two ways to say who is asking put the same identity into the request.
	// CookieAuth runs first and OptionalAuth after it, so a token wins over a
	// cookie. The server key is checked behind both, because an identity can
	// stand in for it.
	next = latere.OptionalAuth(a.validator, next)
	next = latere.CookieAuth(a.client, next)
	// Signing in through the console signs in the machine as well.
	next = newSessionTokenBridge(a.client, a.tokens).wrap(next)
	next = refuseForeignOrigin(hostPort)(next)
	// The log and the wallfacer_* series are not a hook of otel.Handler: it
	// reports a class of status ("2xx") where the series carry the exact one, and
	// leaves out the probes, which are to be counted.
	next = loggingMiddleware(next, reg)
	return otel.Handler(next, "wallfacer", otel.WithSkip(skipTracing))
}

// statusResponseWriter wraps http.ResponseWriter to capture the HTTP status code.
type statusResponseWriter struct {
	http.ResponseWriter
	status int
}

// WriteHeader captures the status code before delegating to the wrapped writer.
func (w *statusResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

// Flush delegates to the wrapped writer's Flush if it implements http.Flusher.
// This is required for SSE streaming through the logging middleware.
func (w *statusResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack delegates to the wrapped writer's Hijack if it implements http.Hijacker.
// This is required for WebSocket upgrades through the logging middleware.
func (w *statusResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("underlying ResponseWriter does not implement http.Hijacker")
}

// skipTracing filters requests that must not produce a server span. The
// Prometheus scrape runs on a fixed interval and would otherwise dominate trace
// volume while saying nothing about user-visible work. A span of an artifact
// would carry the ticket in its address to the collector.
func skipTracing(r *http.Request) bool {
	return r.URL.Path == "/metrics" || isArtifact(r)
}

// isArtifact reports whether the address of r holds a ticket for artifacts.
func isArtifact(r *http.Request) bool {
	return strings.HasPrefix(r.URL.Path, "/artifact/")
}

// isSound reports whether r has a part of a recording, which there is every few seconds
// as long as somebody records.
func isSound(r *http.Request) bool {
	return r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/sound/")
}

// loggingMiddleware logs each HTTP request and records Prometheus metrics. An
// artifact is only counted, for its address is a credential.
// It uses r.Pattern (set by ServeMux in Go 1.22+) as the route label so that
// parameterised routes like "GET …/tasks/{id}" are collapsed to a single
// time series. When r.Pattern is empty it falls back to r.URL.Path.
func loggingMiddleware(next http.Handler, reg *metrics.Registry) http.Handler {
	httpReqs := reg.Counter(
		"wallfacer_http_requests_total",
		"Total number of HTTP requests partitioned by method, route, and status code.",
	)
	httpDur := reg.Histogram(
		"wallfacer_http_request_duration_seconds",
		"HTTP request latency in seconds partitioned by method and route.",
		metrics.DefaultDurationBuckets,
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		dur := time.Since(start)

		// Use the matched pattern when available so parameterised routes are
		// collapsed (e.g. "GET …/tasks/{id}" rather than a unique path per task).
		// Unmatched requests (404, e.g. write methods to unknown paths) have an
		// empty r.Pattern; collapse them into a single sentinel series instead of
		// the raw URL path, which would give unbounded metric label cardinality.
		route := r.Pattern
		if route == "" {
			route = "<unmatched>"
		}

		method := methodLabel(r.Method)
		httpReqs.Inc(map[string]string{
			"method": method,
			"route":  route,
			"status": strconv.Itoa(sw.status),
		})
		httpDur.Observe(map[string]string{
			"method": method,
			"route":  route,
		}, dur.Seconds())

		if strings.HasPrefix(r.URL.Path, "/api/") && (!isSound(r) || sw.status >= http.StatusBadRequest) {
			logger.Handler.Info(r.Method+" "+r.URL.Path, "status", sw.status, "dur", dur.Round(time.Millisecond))
		} else if !isArtifact(r) {
			logger.Handler.Debug(r.Method+" "+r.URL.Path, "status", sw.status, "dur", dur.Round(time.Millisecond))
		}
	})
}

// methodLabel is the method of a request as the metrics have it. Whoever reaches the
// server can invent methods, also without the key, and each label is a series that stays
// in memory.
func methodLabel(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	}
	return "other"
}
