// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"log/slog"
	"os"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/store/postgres"
)

// servingDatabaseURL is the DSN the coordinator's pool opens: the pooler's
// endpoint in WALLFACER_DATABASE_POOL_URL when one is configured, the direct
// endpoint in WALLFACER_DATABASE_URL otherwise. Behind the pooler the pool
// size and not the replica count is this service's claim on the shared
// cluster. The fallback keeps a deployment whose Secret carries only
// WALLFACER_DATABASE_URL serving exactly as it did before the pooler existed.
//
// Migrations do not take this string. They hold a session-scoped advisory lock
// across statements, and a transaction-mode pooler reassigns the backend
// between transactions, so the migrator keeps the direct endpoint.
func servingDatabaseURL() string {
	if pooled := os.Getenv("WALLFACER_DATABASE_POOL_URL"); pooled != "" {
		return pooled
	}
	return os.Getenv("WALLFACER_DATABASE_URL")
}

// newCommentStore selects the coordinator's authoritative comment store. With
// WALLFACER_DATABASE_URL set it uses the durable Postgres store (the system of
// record for the cloud-authoritative comments); otherwise an in-memory store
// (single-replica dev, byte-identical for one process). A Postgres failure
// falls back to memory rather than taking the web server down, since comments
// are best-effort infrastructure.
//
// Any fallback to memory is logged at Error: an in-memory store loses comments
// on restart and shares nothing across replicas, so a misconfigured cloud
// coordinator must be loud, not silent. The unset-DSN path once reached prod
// unnoticed precisely because it logged nothing.
func newCommentStore(ctx context.Context, log *slog.Logger) coordinator.CommentStore {
	dsn := os.Getenv("WALLFACER_DATABASE_URL")
	reason := "WALLFACER_DATABASE_URL unset: comments are in-memory only (lost on restart, not shared across replicas)"
	if dsn != "" {
		// The shared store owns the pool and runs migrations; the comment store
		// borrows the pool. The pool lives for the process, the same lifetime the
		// inline-schema store had. The pool opens the pooler's endpoint and the
		// migrator keeps the direct one it is given here.
		st, err := postgres.New(ctx, servingDatabaseURL(), dsn)
		if err == nil {
			log.InfoContext(ctx, "coordination: using Postgres comment store")
			return coordinator.NewPostgresCommentStore(st.Pool())
		}
		reason = "Postgres comment store unavailable, using in-memory: " + err.Error()
	}
	log.ErrorContext(ctx, "coordination: spec comments NON-DURABLE (in-memory store)",
		"reason", reason)
	return coordinator.NewMemCommentStore()
}
