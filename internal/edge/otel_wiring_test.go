// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	otelapi "go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"latere.ai/x/wallfacer/internal/oteltest"
)

// otlpSink stands in for a collector, so that otel.Bootstrap takes its live path and not the one
// without an address. It returns what the collector got so far, by address.
func otlpSink(t *testing.T) func() map[string]string {
	t.Helper()
	var mu sync.Mutex
	got := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("%s: %v", r.URL.Path, err)
		}
		mu.Lock()
		defer mu.Unlock()
		got[r.URL.Path] += string(body)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", srv.URL)
	// Sample every root span so span assertions are not flaky at the default
	// head-sampling ratio.
	t.Setenv("OTEL_TRACES_SAMPLER_ARG", "1.0")
	return func() map[string]string {
		mu.Lock()
		defer mu.Unlock()
		return maps.Clone(got)
	}
}

// newRunServer boots the run tree and returns it with the server key
// Start generated, which every API request below must present: the
// bearer middleware admits only the SPA shell and /metrics without it.
func newRunServer(t *testing.T) (*ServerComponents, string) {
	t.Helper()
	configDir := t.TempDir()
	envFile := filepath.Join(configDir, ".env")
	if err := os.WriteFile(envFile, []byte("# empty\n"), 0600); err != nil {
		t.Fatalf("write env file: %v", err)
	}
	sc := startServer(t, configDir, ServerConfig{
		LogFormat: "text",
		Addr:      ":0",
		DataDir:   filepath.Join(configDir, "data"),
		EnvFile:   envFile,
	}, testFS(t), testFS(t))
	t.Cleanup(sc.Shutdown)
	return sc, ReadServerAPIKey(configDir)
}

// healthRequest is GET /api/debug/health carrying the server key.
func healthRequest(key string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/api/debug/health", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	return req
}

// TestRunBootstrapsTelemetry is the discriminator for the `run` subcommand:
// instrumentation on the run tree only does anything if the run process
// bootstraps telemetry. Without the Bootstrap call, the global TracerProvider
// stays noop and the global propagator injects no traceparent, so every
// otel.Transport-wrapped client in the run tree is silently inert.
func TestRunBootstrapsTelemetry(t *testing.T) {
	otlpSink(t)

	// Compare provider identity across the call rather than only its type: an
	// earlier test in this package may already have installed an SDK provider,
	// which would make a bare type assertion pass without run registering
	// anything. Pre-fix the provider is untouched, so before and after match.
	before := otelapi.GetTracerProvider()
	_, _ = newRunServer(t)
	after := otelapi.GetTracerProvider()

	if after == before {
		t.Fatalf("run registered no TracerProvider of its own; still %T", after)
	}
	if _, ok := after.(*sdktrace.TracerProvider); !ok {
		t.Fatalf("run did not register an SDK TracerProvider, got %T", after)
	}
	fields := otelapi.GetTextMapPropagator().Fields()
	if !slices.Contains(fields, "traceparent") {
		t.Fatalf("run did not register a W3C propagator, fields = %v", fields)
	}
}

// TestRunExportsTelemetry checks that a collector gets all three kinds from a server. A version of
// the OpenTelemetry SDK that the shared package does not know has once turned all of them off, with
// a line in the log. The key that opens the console from another computer is in none of them. It comes
// in the query of an address, which otelhttp writes into the span of a request and otel.Handler of the
// shared package keeps out of it.
func TestRunExportsTelemetry(t *testing.T) {
	received := otlpSink(t)
	sc, key := newRunServer(t)
	sc.Srv.Handler.ServeHTTP(httptest.NewRecorder(), healthRequest(key))
	sc.Srv.Handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/?token="+key, nil))
	sc.Shutdown() // it sends what waits

	got := received()
	for path, all := range got {
		if strings.Contains(all, key) {
			t.Errorf("%s got the key of the server, which was in the address of a page", path)
		}
	}
	for path, want := range map[string]string{
		"/v1/traces":  "GET /api/debug/health",
		"/v1/metrics": "go.goroutine.count",
		"/v1/logs":    "shutdown complete",
	} {
		if !strings.Contains(got[path], want) || !strings.Contains(got[path], "wallfacer") {
			t.Errorf("%s got %d bytes without %q of the service wallfacer", path, len(got[path]), want)
		}
	}
}

// TestRunServerRecordsServerSpan is the discriminator for the run server's
// inbound path: it fails when the run handler chain is not wrapped in
// otel.Handler, which is exactly the pre-fix state. A type assertion on the
// middleware stack could not tell the two apart.
func TestRunServerRecordsServerSpan(t *testing.T) {
	rec := oteltest.Install(t)
	sc, key := newRunServer(t)

	req := healthRequest(key)
	rr := httptest.NewRecorder()
	sc.Srv.Handler.ServeHTTP(rr, req)

	var server []string
	for _, span := range rec.Ended() {
		if span.SpanKind() == trace.SpanKindServer {
			server = append(server, span.Name())
		}
	}
	if len(server) == 0 {
		t.Fatalf("run server recorded no server span for %s; the handler chain is not wrapped in otel.Handler", req.URL.Path)
	}

	if got := rr.Header().Get("X-Trace-Id"); got == "" {
		t.Error("run server did not set the X-Trace-Id response header")
	}
}

// TestRunServerSkipsMetricsScrapeSpan verifies the Prometheus scrape produces no
// server span. The scrape runs on a fixed interval and would otherwise dominate
// trace volume. The test serves an ordinary request afterwards and requires a
// span for it, so it fails on a deleted WithSkip and not merely on a process
// that records nothing at all.
func TestRunServerSkipsMetricsScrapeSpan(t *testing.T) {
	rec := oteltest.Install(t)
	sc, key := newRunServer(t)

	serverSpans := func() int { return len(oteltest.SpanNames(rec, trace.SpanKindServer)) }

	rr := httptest.NewRecorder()
	sc.Srv.Handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /metrics = %d, want 200", rr.Code)
	}
	if n := serverSpans(); n != 0 {
		t.Fatalf("metrics scrape recorded %d server span(s); it must be skipped", n)
	}

	sc.Srv.Handler.ServeHTTP(httptest.NewRecorder(), healthRequest(key))
	if n := serverSpans(); n == 0 {
		t.Fatal("no server span for an ordinary request; the provider is inert, so the skip assertion above proved nothing")
	}
}

// TestRunServerPreservesPrometheusSeries pins the wallfacer_* series through the
// otel.Handler wrapper. The Prometheus middleware stays inside otel.Handler
// rather than moving to WithMetricsHook precisely so these label values do not
// change: the hook reports a status class ("2xx"), while this counter carries
// the exact status code.
func TestRunServerPreservesPrometheusSeries(t *testing.T) {
	oteltest.Install(t)
	sc, key := newRunServer(t)

	sc.Srv.Handler.ServeHTTP(httptest.NewRecorder(), healthRequest(key))

	rr := httptest.NewRecorder()
	sc.Srv.Handler.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := rr.Body.String()

	for _, want := range []string{
		`wallfacer_http_requests_total{method="GET",route="GET /api/debug/health",status="200"}`,
		`wallfacer_http_request_duration_seconds_count{method="GET",route="GET /api/debug/health"}`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics output missing series %s", want)
		}
	}
}
