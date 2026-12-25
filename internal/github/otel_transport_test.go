// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github_test

import (
	"testing"

	"go.opentelemetry.io/otel/trace"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/github/githubtest"
	"latere.ai/x/wallfacer/internal/oteltest"
)

func TestRequestsCarryTheTrace(t *testing.T) {
	rec := oteltest.Install(t)
	gh := githubtest.New(t)
	srv := oteltest.NewServer(t, gh.Config.Handler)
	app := gh.App
	app.URL = srv.URL
	if _, err := github.NewConnection(func() github.App { return app }, &githubtest.Kept{}).Connect(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv.RequireTraceparent(t)
	if names := oteltest.SpanNames(rec, trace.SpanKindClient); len(names) == 0 {
		t.Error("no span of a request was recorded")
	}
}
