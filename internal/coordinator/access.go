// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"

	"latere.ai/x/wallfacer/internal/boardkey"
	"latere.ai/x/wallfacer/internal/speccomment"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// access is what an instance may have of the comments on a repository. Everything that is
// done with a thread asks its method to.
//
// A thread is bound to a key that is in the repository, and is there for whoever has shown
// that key. The coordinator cannot tell a key that is there from one that somebody made up,
// so nobody registers one: only the author of a thread binds it. Whoever makes a key up
// binds their own threads to it and takes nothing away from anybody else.
type access struct {
	tenant string
	repo   string          // empty when the person cannot read it
	newest string          // the hash of the key for what is written now, or empty
	shown  map[string]bool // the hashes of all keys that the instance has shown
}

func accessOf(p Principal, m Manifest, repo string) access {
	a := access{tenant: tenantKey(p), shown: map[string]bool{}}
	for _, w := range m.Workspaces {
		if w.Remote != repo || !w.Readable {
			continue
		}
		a.repo = repo
		for _, key := range w.CommentKeys {
			if key == "" {
				continue
			}
			hash := boardkey.Hash(key)
			a.shown[hash] = true
			if a.newest == "" {
				a.newest = hash
			}
		}
	}
	return a
}

// to reports whether the instance may have a thread, and do something with it. One without
// a key is there for whoever says that they can read the repository.
func (a access) to(t speccomment.Thread) bool {
	return a.repo == t.WorkspaceID && a.tenant == t.OrgID && (t.Key == "" || a.shown[t.Key])
}

// Registered follows a manifest of an instance that came in place of another one, which is
// empty for the first. It sends the comments on the repositories in it.
func (s *CommentService) Registered(ctx context.Context, inst Instance, before Manifest) {
	for _, repo := range inst.Manifest.Readable() {
		if a := accessOf(inst.Principal, inst.Manifest, repo); a.newest != "" {
			s.bind(ctx, inst.Principal, a)
			if !accessOf(inst.Principal, before, repo).shown[a.newest] {
				s.tellOthers(ctx, inst, a)
			}
		}
	}
	s.SyncTo(ctx, inst)
}

// bind gives the threads of a person that have no key the one that their instance has shown.
// Without it they stay as they are until the next manifest.
func (s *CommentService) bind(ctx context.Context, author Principal, a access) {
	release, err := s.take(ctx)
	if err != nil {
		return // the connection has ended
	}
	defer release()
	if err := s.store.Bind(ctx, a.tenant, a.repo, author.Sub, a.newest); err != nil {
		s.log.WarnContext(ctx, "coordinator: comments do not get a key", "repo", a.repo, "err", err)
	}
}

// tellOthers has the other instances of a tenant ask their hosts once nobody but inst has
// shown a key. They would find it within the hour, and get no comment that is bound to it
// before. All of them are told, and not for which repository: whoever cannot read it does not
// learn that somebody comments there.
func (s *CommentService) tellOthers(ctx context.Context, inst Instance, a access) {
	var others []Instance
	for _, other := range s.reg.All() {
		if other.connection == inst.connection || tenantKey(other.Principal) != a.tenant {
			continue
		}
		if accessOf(other.Principal, other.Manifest, a.repo).shown[a.newest] {
			return
		}
		others = append(others, other)
	}
	for _, other := range others {
		if err := other.Conn.Send(teamboard.Notice{Type: teamboard.FrameKeys}); err != nil {
			s.notSent(ctx, other, err)
		}
	}
}
