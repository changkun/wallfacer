// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"net/http"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"latere.ai/x/wallfacer/internal/auth/latere/lateretest"
	"latere.ai/x/wallfacer/internal/oteltest"
)

// What a request asks of another service must record a client span and send W3C
// trace context along. These tests issue a real request and assert on both,
// rather than on the transport's type: a type assertion passes just as well
// against an inert transport in a process that never registered a
// TracerProvider or a propagator.

func TestSignInServicePropagatesTraceContext(t *testing.T) {
	rec := oteltest.Install(t)
	service, pages := openPages(t, 0)
	service.SaveSignIn(signInFile(t), "latere-cli")
	service.PutIn(lateretest.Organization{ID: "acme"})

	pages[0].who()
	pages[0].send(http.MethodPost, "/logout", "")

	if len(service.Asked("/me/orgs")) == 0 || len(service.Asked("/revoke")) == 0 || !service.Traced() {
		t.Error("a request to the sign-in service does not say to which trace it belongs")
	}
	if names := oteltest.SpanNames(rec, trace.SpanKindClient); len(names) == 0 {
		t.Fatal("the request to the sign-in service recorded no client span")
	}
}

func TestSandboxProxyClientPropagatesTraceContext(t *testing.T) {
	rec := oteltest.Install(t)
	srv := oteltest.NewServer(t, nil)

	p := newSandboxProxy(sandboxProxyConfig{}, nil)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := p.Client.Do(req)
	if err != nil {
		t.Fatalf("sandbox proxy request: %v", err)
	}
	_ = resp.Body.Close()

	srv.RequireTraceparent(t)
	if names := oteltest.SpanNames(rec, trace.SpanKindClient); len(names) == 0 {
		t.Fatal("sandbox proxy client recorded no client span")
	}
}
