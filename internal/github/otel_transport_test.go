// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"net/http"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"latere.ai/x/wallfacer/internal/oteltest"
)

// requireTraced has send issue one request to a recording server and checks that
// it left a client span and carried the W3C trace context.
func requireTraced(t *testing.T, send func(baseURL string)) {
	t.Helper()
	rec := oteltest.Install(t)
	srv := oteltest.NewServer(t, nil)
	send(srv.URL)
	srv.RequireTraceparent(t)
	if names := oteltest.SpanNames(rec, trace.SpanKindClient); len(names) == 0 {
		t.Fatal("no client span recorded")
	}
}

func TestClientPropagatesTraceContext(t *testing.T) {
	requireTraced(t, func(baseURL string) {
		_, _ = (&Client{BaseURL: baseURL}).Do(t.Context(), liveToken(), http.MethodGet, "/user", nil)
	})
}

func TestBrokerPropagatesTraceContext(t *testing.T) {
	requireTraced(t, func(baseURL string) {
		_, _ = (&HTTPBroker{AuthBaseURL: baseURL, TokenSource: staticSource("t")}).Token(t.Context(), Principal{})
	})
}
