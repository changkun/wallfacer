// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/store/postgres/postgrestest"
)

// A server that keeps nothing says so as an error, with the cause. One where
// people sign in does not start when the database it was given cannot be used.
func TestStorage_SaysWhyNothingIsKept(t *testing.T) {
	for _, tc := range []struct{ name, dsn, cause string }{
		{"no database", "", "WALLFACER_DATABASE_URL is not set"},
		{"an address that is none", "postgres://u:p@127.0.0.1:port/wallfacer", "invalid port"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("WALLFACER_DATABASE_URL", tc.dsn)
			t.Setenv("WALLFACER_DATABASE_POOL_URL", "")
			var log bytes.Buffer
			kept, err := openStorage(t.Context(), slog.New(slog.NewTextHandler(&log, nil)), false)
			if err != nil || kept.comments == nil {
				t.Fatalf("no store: %v", err)
			}
			if kept.turns != nil {
				t.Error("it waits for others, who cannot know what is in its memory")
			}
			for _, want := range []string{"level=ERROR", "in memory", tc.cause} {
				if !strings.Contains(log.String(), want) {
					t.Errorf("log lacks %q: %s", want, &log)
				}
			}
			_, err = openStorage(t.Context(), slog.New(slog.DiscardHandler), true)
			switch {
			case tc.dsn == "" && err != nil:
				t.Errorf("trying the server needs a database: %v", err)
			case tc.dsn != "" && (err == nil || !strings.Contains(err.Error(), tc.cause) || !strings.Contains(err.Error(), "WALLFACER_DATABASE_URL")):
				t.Errorf("people would sign in to a server that forgets them: %v", err)
			}
		})
	}
}

// What people do is there again after a restart.
func TestStorage_KeepsPeopleInTheDatabase(t *testing.T) {
	dsn := postgrestest.URL(t)
	t.Setenv("WALLFACER_DATABASE_URL", dsn)
	t.Setenv("WALLFACER_DATABASE_POOL_URL", "")
	open := func() storage {
		kept, err := openStorage(t.Context(), slog.New(slog.DiscardHandler), true)
		if err != nil {
			t.Fatal(err)
		}
		return kept
	}
	before := open()
	secret, err := before.people.SignIn(t.Context(), "company", signin.Identity{Issuer: "https://login.example.com", Subject: "1", Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	before.close()
	after := open()
	defer after.close()
	if who, err := after.people.Session(t.Context(), secret); err != nil || who.Name != "Ada" {
		t.Errorf("after a restart the session is that of %+v, %v", who, err)
	}
}

// The computers that only pass comments on are in the memory of one process, too.
func TestStorage_TakesTurnsWithoutASignIn(t *testing.T) {
	t.Setenv("WALLFACER_DATABASE_URL", postgrestest.URL(t))
	t.Setenv("WALLFACER_DATABASE_POOL_URL", "")
	kept, err := openStorage(t.Context(), slog.New(slog.DiscardHandler), false)
	if err != nil {
		t.Fatal(err)
	}
	defer kept.close()
	if kept.turns == nil {
		t.Error("two processes would serve at one database")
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
