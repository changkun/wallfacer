// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/oteltest"
	"latere.ai/x/wallfacer/internal/server/tables/pgtables"
	"latere.ai/x/wallfacer/internal/webserver"
)

// logged returns what the program logs from now on.
func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var log bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	// The logger from before cannot be put back: it writes to where SetDefault has led it.
	t.Cleanup(func() { slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil))) })
	return &log
}

// The address of an invitation lets in whoever has it, and that of a computer that asks to join
// is a part of what lets it in. Neither is in a trace or in the log, also when the request fails.
func TestAddresses_WithASecretAreNotWrittenDown(t *testing.T) {
	const secret = "s3cret"
	spans, log := oteltest.Install(t), logged(t)

	pool, err := pgxpool.New(t.Context(), "postgres://nobody@127.0.0.1:1/none?connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	s, err := serverOn(t, pgtables.New(pool), nil, "http://localhost:8080")
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	s.Mount(mux)
	if err := webserver.Mount(mux, console, func(*http.Request) webserver.Settings { return webserver.Settings{} }); err != nil {
		t.Fatal(err)
	}
	addresses := []string{"GET /invite/" + secret, "GET //api/invitations/" + secret, "GET /connect?code=" + secret, "GET /signin/company/callback?state=x&code=" + secret}
	for _, route := range apicontract.On(apicontract.Server) {
		pattern := route.FullPattern()
		if address := strings.NewReplacer("{secret}", secret, "{code}", secret).Replace(pattern); address != pattern {
			addresses = append(addresses, address)
		}
	}
	if len(addresses) != 8 {
		t.Errorf("the addresses with a secret are %q", addresses)
	}

	served, standsBy := traced(mux), (&door{why: errStarts}).withProbes()
	// An organization can be called Invite.
	for _, address := range append(addresses, "GET /api/me/profile", "GET /api/o/invite/members") {
		method, path, _ := strings.Cut(address, " ")
		for _, h := range []http.Handler{served, standsBy} {
			req := httptest.NewRequestWithContext(t.Context(), method, "http://localhost:8080"+path, nil)
			req.AddCookie(&http.Cookie{Name: "wallfacer_session", Value: "x"})
			h.ServeHTTP(httptest.NewRecorder(), req)
		}
	}

	text := log.String()
	if strings.Contains(text, secret) {
		t.Errorf("the log has the secret:\n%s", text)
	}
	for _, path := range []string{"/api/invitations/...", "/api/me/profile", "/api/o/invite/members"} {
		if !strings.Contains(text, "path="+path+" ") {
			t.Errorf("the log does not name %s:\n%s", path, text)
		}
	}
	if len(spans.Ended()) == 0 {
		t.Error("there is no span of any request")
	}
	for _, span := range spans.Ended() {
		if all := fmt.Sprint(span.Name(), span.Attributes(), span.Events(), span.Status()); strings.Contains(all, secret) {
			t.Errorf("a span has the secret: %s", all)
		}
	}
}
