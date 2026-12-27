// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/store/postgres"
)

// servingDatabaseURL is the DSN the server's pool opens: the pooler's endpoint in
// WALLFACER_DATABASE_POOL_URL when one is configured, the direct endpoint in
// WALLFACER_DATABASE_URL otherwise. Behind the pooler the pool size and not the
// replica count is this service's claim on the shared cluster. The fallback
// keeps a deployment whose Secret carries only WALLFACER_DATABASE_URL serving
// exactly as it did before the pooler existed.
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

// storage is what the server keeps: comments, and the people who sign in to it.
type storage struct {
	comments coordinator.CommentStore
	people   *directory.Directory
	close    func()
}

// openStorage opens the database in WALLFACER_DATABASE_URL, the system of record.
// Without one everything is in memory, for one process and until it ends, which
// is logged as an error: somebody who set the server up for others has to hear
// that nothing is kept.
//
// With a database that is configured and cannot be used, a server that only
// passes comments on does the same, because comments still reach whoever is
// connected. One where people sign in does not start: it would know none of them,
// take each for a new person, and tell the computers that joined that they are no
// longer connected.
func openStorage(ctx context.Context, log *slog.Logger, peopleSignIn bool) (storage, error) {
	const lost = "the server keeps everything in memory: it is lost at a restart and not shared with another replica"
	dsn := os.Getenv("WALLFACER_DATABASE_URL")
	if dsn == "" {
		log.ErrorContext(ctx, lost, "reason", "WALLFACER_DATABASE_URL is not set")
		return inMemory(), nil
	}
	st, err := postgres.New(ctx, servingDatabaseURL(), dsn)
	if err == nil {
		log.InfoContext(ctx, "the server keeps everything in the database of WALLFACER_DATABASE_URL")
		return storage{coordinator.NewPostgresCommentStore(st.Pool()), directory.New(tables.NewPostgres(st.Pool())), st.Close}, nil
	}
	if peopleSignIn {
		return storage{}, fmt.Errorf("open the database of WALLFACER_DATABASE_URL: %w", err)
	}
	log.ErrorContext(ctx, lost, "reason", "the database of WALLFACER_DATABASE_URL cannot be used", "error", err)
	return inMemory(), nil
}

func inMemory() storage {
	return storage{coordinator.NewMemCommentStore(), directory.New(tables.NewMemory()), func() {}}
}
