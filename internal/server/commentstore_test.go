// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

// A web server that cannot keep comments says so as an error, with the cause.
func TestCommentStore_SaysWhyCommentsAreNotKept(t *testing.T) {
	for _, tc := range []struct{ name, dsn, cause string }{
		{"no database", "", "WALLFACER_DATABASE_URL unset"},
		{"an address that is none", "postgres://u:p@127.0.0.1:port/wallfacer", "invalid port"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WALLFACER_DATABASE_URL", tc.dsn)
			t.Setenv("WALLFACER_DATABASE_POOL_URL", "")
			var log bytes.Buffer
			if newCommentStore(t.Context(), slog.New(slog.NewTextHandler(&log, nil))) == nil {
				t.Fatal("no store")
			}
			for _, want := range []string{"level=ERROR", "in-memory", tc.cause} {
				if !strings.Contains(log.String(), want) {
					t.Errorf("log lacks %q: %s", want, &log)
				}
			}
		})
	}
}

// TestServingDatabaseURLPrefersThePool pins which endpoint the coordinator's
// pool opens. The pooled DSN is the claim on the cluster that does not move
// with the replica count, so it wins whenever it is set.
func TestServingDatabaseURLPrefersThePool(t *testing.T) {
	t.Setenv("WALLFACER_DATABASE_URL", "postgres://u:p@directhost.invalid:5432/wallfacer")
	t.Setenv("WALLFACER_DATABASE_POOL_URL", "postgres://u:p@pooled.invalid:25061/wallfacer-pool")
	want := "postgres://u:p@pooled.invalid:25061/wallfacer-pool"
	if got := servingDatabaseURL(); got != want {
		t.Fatalf("servingDatabaseURL() = %q, want the pooled endpoint %q", got, want)
	}
}

// TestServingDatabaseURLFallsBackToDirect pins the behavior of a deployment
// whose Secret does not carry the pooled key: it serves on the direct endpoint
// exactly as it did before the pooler existed.
func TestServingDatabaseURLFallsBackToDirect(t *testing.T) {
	t.Setenv("WALLFACER_DATABASE_URL", "postgres://u:p@directhost.invalid:5432/wallfacer")
	t.Setenv("WALLFACER_DATABASE_POOL_URL", "")
	want := "postgres://u:p@directhost.invalid:5432/wallfacer"
	if got := servingDatabaseURL(); got != want {
		t.Fatalf("servingDatabaseURL() = %q, want the direct endpoint %q", got, want)
	}
}
