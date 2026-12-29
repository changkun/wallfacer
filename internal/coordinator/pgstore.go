// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"encoding/json/v2"
	"maps"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"latere.ai/x/wallfacer/internal/speccomment"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// pgStore is the durable, Postgres-backed CommentStore. Every query is scoped by
// org (the tenant boundary), so a forged repo claim never reaches another org's
// threads. It shares the Wallfacer database with the projection rollups.
type pgStore struct {
	pool *pgxpool.Pool
}

// NewPostgresCommentStore returns a durable comment store backed by pool. The
// pool and its migrations are owned by internal/store/postgres; this store
// borrows the pool and never closes it, since other domain stores share it.
func NewPostgresCommentStore(pool *pgxpool.Pool) CommentStore {
	return &pgStore{pool: pool}
}

func (s *pgStore) ThreadsForRepo(ctx context.Context, org, repo string) ([]speccomment.Thread, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, workspace_id, spec_path, anchor, author_sub, created_at,
		       resolved, resolved_by, resolved_at, status, key_hash
		FROM spec_comment_threads
		WHERE org_id = $1 AND workspace_id = $2
		ORDER BY id`, org, repo)
	if err != nil {
		return nil, err
	}
	threads, byID, err := scanThreads(rows)
	if err != nil {
		return nil, err
	}
	if len(threads) == 0 {
		return nil, nil
	}
	if err := s.loadComments(ctx, byID); err != nil {
		return nil, err
	}
	out := make([]speccomment.Thread, len(threads))
	for i, id := range threads {
		out[i] = *byID[id]
	}
	return out, nil
}

func (s *pgStore) GetThread(ctx context.Context, org, threadID string) (speccomment.Thread, bool, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, org_id, workspace_id, spec_path, anchor, author_sub, created_at,
		       resolved, resolved_by, resolved_at, status, key_hash
		FROM spec_comment_threads
		WHERE org_id = $1 AND id = $2`, org, threadID)
	if err != nil {
		return speccomment.Thread{}, false, err
	}
	order, byID, err := scanThreads(rows)
	if err != nil {
		return speccomment.Thread{}, false, err
	}
	if len(order) == 0 {
		return speccomment.Thread{}, false, nil
	}
	if err := s.loadComments(ctx, byID); err != nil {
		return speccomment.Thread{}, false, err
	}
	return *byID[order[0]], true, nil
}

// PutThread upserts a thread and its comments in one transaction. v1 never
// deletes comments, so absent comments are not pruned.
func (s *pgStore) PutThread(ctx context.Context, t speccomment.Thread) error {
	anchorJSON, err := json.Marshal(t.Anchor, jsonopt.Write)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// anchor is jsonb and NOT NULL, and the encoding is bound as text. A byte
	// slice is sent as bytea, which reaches the server as a hex literal that
	// json refuses with SQLSTATE 22P02 whenever a parameter is encoded without
	// the server describing the statement first.
	if _, err := tx.Exec(ctx, `
		INSERT INTO spec_comment_threads
			(id, org_id, workspace_id, spec_path, anchor, author_sub, created_at, resolved, resolved_by, resolved_at, status, key_hash)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (id) DO UPDATE SET
			anchor = EXCLUDED.anchor,
			resolved = EXCLUDED.resolved,
			resolved_by = EXCLUDED.resolved_by,
			resolved_at = EXCLUDED.resolved_at,
			status = EXCLUDED.status`,
		t.ID, t.OrgID, t.WorkspaceID, t.SpecPath, string(anchorJSON), t.AuthorSub, t.CreatedAt,
		t.Resolved, t.ResolvedBy, nullableTime(t.ResolvedAt), t.Status, t.Key); err != nil {
		return err
	}

	for _, c := range t.Comments {
		if _, err := tx.Exec(ctx, `
			INSERT INTO spec_comments (id, thread_id, parent_id, author_sub, agent, body, created_at, edited_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (id) DO UPDATE SET
				body = EXCLUDED.body,
				edited_at = EXCLUDED.edited_at`,
			c.ID, t.ID, c.ParentID, c.AuthorSub, c.Agent, c.Body, c.CreatedAt, nullableTime(c.EditedAt)); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *pgStore) Bind(ctx context.Context, org, repo, author, key string) error {
	_, err := s.pool.Exec(ctx, `
		UPDATE spec_comment_threads SET key_hash = $1
		WHERE org_id = $2 AND workspace_id = $3 AND author_sub = $4 AND key_hash = ''`, key, org, repo, author)
	return err
}

// loadComments fills the Comments slice of each thread in byID with one query.
func (s *pgStore) loadComments(ctx context.Context, byID map[string]*speccomment.Thread) error {
	ids := slices.Collect(maps.Keys(byID))
	rows, err := s.pool.Query(ctx, `
		SELECT id, thread_id, parent_id, author_sub, agent, body, created_at, edited_at
		FROM spec_comments
		WHERE thread_id = ANY($1)
		ORDER BY id`, ids)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c speccomment.Comment
		var editedAt *time.Time
		if err := rows.Scan(&c.ID, &c.ThreadID, &c.ParentID, &c.AuthorSub, &c.Agent, &c.Body, &c.CreatedAt, &editedAt); err != nil {
			return err
		}
		if editedAt != nil {
			c.EditedAt = *editedAt
		}
		if t := byID[c.ThreadID]; t != nil {
			t.Comments = append(t.Comments, c)
		}
	}
	return rows.Err()
}

// scanThreads scans thread rows into a slice (preserving order) and an id index.
func scanThreads(rows pgx.Rows) (order []string, byID map[string]*speccomment.Thread, err error) {
	defer rows.Close()
	byID = make(map[string]*speccomment.Thread)
	for rows.Next() {
		var t speccomment.Thread
		var anchorJSON []byte
		var resolvedAt *time.Time
		if err := rows.Scan(&t.ID, &t.OrgID, &t.WorkspaceID, &t.SpecPath, &anchorJSON,
			&t.AuthorSub, &t.CreatedAt, &t.Resolved, &t.ResolvedBy, &resolvedAt, &t.Status, &t.Key); err != nil {
			return nil, nil, err
		}
		if err := json.Unmarshal(anchorJSON, &t.Anchor, jsonopt.Read); err != nil {
			return nil, nil, err
		}
		if resolvedAt != nil {
			t.ResolvedAt = *resolvedAt
		}
		tc := t
		byID[t.ID] = &tc
		order = append(order, t.ID)
	}
	return order, byID, rows.Err()
}

// nullableTime maps a zero time.Time to SQL NULL (and back on read), so an
// unresolved thread or an unedited comment stores NULL rather than the zero ts.
func nullableTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
