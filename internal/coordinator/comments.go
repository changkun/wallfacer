// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/speccomment"
)

// CommentService is the coordinator's authoritative spec-comment capability. It
// applies create/reply/resolve/reopen ops a local instance relays up the
// connection: it mints the ULID, stamps AuthorSub and OrgID from the validated
// connection principal (never the wire), persists to the durable store, then
// fans the authoritative thread out to other instances serving the same repo in
// the same org. It is the one place that writes comment state.
type CommentService struct {
	// People gives the names of authors by their AuthorSub. It is asked at each event, so
	// that a new name reaches comments that are there already. Without it, comments go
	// out with the ids alone.
	People func(ctx context.Context, ids []string) (map[string]speccomment.Person, error)

	store CommentStore
	reg   *Registry
	log   *slog.Logger
	now   func() time.Time
}

// NewCommentService returns a comment capability backed by store and reg.
func NewCommentService(store CommentStore, reg *Registry) *CommentService {
	return &CommentService{store: store, reg: reg, log: slog.Default(), now: time.Now}
}

// errInvalid is returned for malformed ops (missing repo, body, or target).
var errInvalid = errors.New("invalid comment op")

// Apply validates, persists, and fans out one op from an instance. Its
// principal is the validated JWT identity; org and author are taken from it, so
// a client cannot forge attribution or reach another tenant. Apply returns an
// error for a malformed op, or one about a repository that the person cannot read.
func (s *CommentService) Apply(ctx context.Context, from Instance, ev speccomment.Event) error {
	if ev.Repo == "" || from.Principal.Sub == "" {
		return fmt.Errorf("%w: missing repo or principal", errInvalid)
	}
	switch ev.Op {
	case speccomment.OpCreate:
		return s.create(ctx, from, ev)
	case speccomment.OpReply:
		return s.reply(ctx, from, ev)
	case speccomment.OpResolve:
		return s.setResolved(ctx, from, ev, true)
	case speccomment.OpReopen:
		return s.setResolved(ctx, from, ev, false)
	case speccomment.OpOutdated:
		return s.setOutdated(ctx, from, ev)
	default:
		return fmt.Errorf("%w: unsupported op %q", errInvalid, ev.Op)
	}
}

func (s *CommentService) create(ctx context.Context, from Instance, ev speccomment.Event) error {
	p := from.Principal
	may := accessOf(p, from.Manifest, ev.Repo)
	if may.repo == "" {
		return fmt.Errorf("%w: the person cannot read %s", errInvalid, ev.Repo)
	}
	if ev.Thread == nil || ev.Thread.SpecPath == "" {
		return fmt.Errorf("%w: create needs a thread with a spec_path", errInvalid)
	}
	root, ok := ev.Thread.Root()
	if !ok || root.Body == "" {
		return fmt.Errorf("%w: create needs a root comment body", errInvalid)
	}
	if err := ev.Thread.CanBegin(); err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	now := s.now()
	t := speccomment.Thread{
		ID:          speccomment.NewID(),
		OrgID:       may.tenant,
		WorkspaceID: ev.Repo,
		SpecPath:    ev.Thread.SpecPath,
		Anchor:      ev.Thread.Anchor,
		AuthorSub:   p.Sub,
		CreatedAt:   now,
		Status:      speccomment.StatusActive,
		Key:         may.newest,
	}
	t.Comments = []speccomment.Comment{{
		ID:        speccomment.NewID(),
		ThreadID:  t.ID,
		AuthorSub: p.Sub,
		Body:      root.Body,
		CreatedAt: now,
	}}
	if err := s.store.PutThread(ctx, t); err != nil {
		return err
	}
	s.fanout(ctx, speccomment.OpCreate, t)
	return nil
}

// thread returns the thread an op names. It is also the permission check: a
// member of the tenant that owns the thread, who can read its repository and has shown the
// key of the thread, may reply to it, settle it and reopen it, and to anyone else the
// thread does not exist.
func (s *CommentService) thread(ctx context.Context, from Instance, id string) (speccomment.Thread, error) {
	t, ok, err := s.store.GetThread(ctx, tenantKey(from.Principal), id)
	if err != nil {
		return speccomment.Thread{}, err
	}
	if !ok || !accessOf(from.Principal, from.Manifest, t.WorkspaceID).to(t) {
		return speccomment.Thread{}, fmt.Errorf("%w: unknown thread", errInvalid)
	}
	return t, nil
}

func (s *CommentService) reply(ctx context.Context, from Instance, ev speccomment.Event) error {
	p := from.Principal
	if ev.Comment == nil || ev.Comment.ThreadID == "" || ev.Comment.Body == "" {
		return fmt.Errorf("%w: reply needs a thread_id and body", errInvalid)
	}
	t, err := s.thread(ctx, from, ev.Comment.ThreadID)
	if err != nil {
		return err
	}
	c, err := t.Admit(speccomment.Comment{ThreadID: t.ID, ParentID: ev.Comment.ParentID, Agent: ev.Comment.Agent, Body: ev.Comment.Body})
	if err != nil {
		return fmt.Errorf("%w: %w", errInvalid, err)
	}
	c.ID, c.AuthorSub, c.CreatedAt = speccomment.NewID(), p.Sub, s.now()
	// An earlier version of Wallfacer sends an answer until it finds all of it in the thread,
	// so it would send one that was cut again and again.
	if c.Agent && slices.ContainsFunc(t.Comments, func(said speccomment.Comment) bool {
		return said.Agent && said.AuthorSub == p.Sub && said.ParentID == c.ParentID && said.Keeps(ev.Comment.Body)
	}) {
		return nil
	}
	t.Comments = append(t.Comments, c)
	if err := s.store.PutThread(ctx, t); err != nil {
		return err
	}
	s.fanout(ctx, speccomment.OpReply, t)
	return nil
}

func (s *CommentService) setResolved(ctx context.Context, from Instance, ev speccomment.Event, resolved bool) error {
	p := from.Principal
	if ev.Thread == nil || ev.Thread.ID == "" {
		return fmt.Errorf("%w: resolve/reopen needs a thread id", errInvalid)
	}
	t, err := s.thread(ctx, from, ev.Thread.ID)
	if err != nil {
		return err
	}
	now := s.now()
	op := speccomment.OpResolve
	if resolved {
		t.Resolved = true
		t.ResolvedBy = p.Sub
		t.ResolvedAt = now
		t.Status = speccomment.StatusResolved
	} else {
		t.Resolved = false
		t.ResolvedBy = ""
		t.ResolvedAt = time.Time{}
		t.Status = speccomment.StatusActive
		op = speccomment.OpReopen
	}
	// Persist before fanning out, matching create/reply. Fanning out first
	// would push the authoritative thread to peers even when the store write
	// then fails, leaving originator, peers, and store disagreeing.
	if err := s.store.PutThread(ctx, t); err != nil {
		return err
	}
	s.fanout(ctx, op, t)
	return nil
}

// setOutdated files a thread away as no-longer-relevant: a terminal verdict,
// distinct from resolve (which is reversible by reopen). The thread leaves the
// triage list and every spec highlight — repositionThread short-circuits a
// StatusOutdated thread to a non-orphaned, non-inline result — but it is
// retained, not hard-deleted. Reachable from the triage list. Gated by the same
// tenant boundary as resolve.
func (s *CommentService) setOutdated(ctx context.Context, from Instance, ev speccomment.Event) error {
	if ev.Thread == nil || ev.Thread.ID == "" {
		return fmt.Errorf("%w: outdated needs a thread id", errInvalid)
	}
	t, err := s.thread(ctx, from, ev.Thread.ID)
	if err != nil {
		return err
	}
	t.Status = speccomment.StatusOutdated
	// Persist before fanning out, matching setResolved: a failed store write
	// must not leave peers ahead of the store.
	if err := s.store.PutThread(ctx, t); err != nil {
		return err
	}
	s.fanout(ctx, speccomment.OpOutdated, t)
	return nil
}

// tenantKey is the isolation key for a principal: the org when present, else the
// user (a personal-scope tenant). It keys the store and the fan-out so personal
// comments stay private to one user's own instances while org comments are shared
// across the org. Cross-tenant access is structurally impossible either way.
func tenantKey(p Principal) string {
	if p.OrgID != "" {
		return p.OrgID
	}
	return "u:" + p.Sub
}

// fanout pushes the authoritative thread to every instance that may have it, including the
// originator (which adopts the coordinator's ids). The check is the boundary:
// InstancesForRemote spans tenants, and does not look at keys.
func (s *CommentService) fanout(ctx context.Context, op string, t speccomment.Thread) {
	t, fits := s.fit(ctx, t)
	if !fits {
		return
	}
	ev := speccomment.Event{Type: FrameSpecComment, Op: op, Repo: t.WorkspaceID, Thread: &t, People: s.authors(ctx, t)}
	for _, inst := range s.reg.InstancesForRemote(t.WorkspaceID) {
		if !accessOf(inst.Principal, inst.Manifest, t.WorkspaceID).to(t) {
			continue
		}
		if err := inst.Conn.Send(ev); err != nil {
			s.notSent(ctx, inst, err)
		}
	}
}

// fit returns a thread as it goes into a frame, or false when it does not go into any.
func (s *CommentService) fit(ctx context.Context, t speccomment.Thread) (speccomment.Thread, bool) {
	if t.Fits() {
		return t, true
	}
	short, fits := t.Cut()
	s.log.WarnContext(ctx, "coordinator: a thread of comments from before there was a limit is too large; its texts are cut, or it is not sent at all",
		"thread", t.ID, "repo", t.WorkspaceID, "sent", fits)
	return short, fits
}

// notSent logs a frame that an instance does not get. Why a connection has ended is in the log
// of the connection.
func (s *CommentService) notSent(ctx context.Context, inst Instance, err error) {
	level := slog.LevelDebug
	if errors.Is(err, errTooLarge) {
		level = slog.LevelWarn
	}
	s.log.Log(ctx, level, "coordinator: a frame is not sent", "instance", inst.ID(), "err", err)
}

// authors names whoever wrote in the threads. The comments go out also when their names
// cannot be read. A picture can be in its address, so together they can be too large for a
// frame, and then go without.
func (s *CommentService) authors(ctx context.Context, threads ...speccomment.Thread) map[string]speccomment.Person {
	ids := speccomment.Authors(threads...)
	if s.People == nil || len(ids) == 0 {
		return nil
	}
	people, err := s.People(ctx, ids)
	if err != nil {
		s.log.WarnContext(ctx, "coordinator: the names of authors cannot be read", "err", err)
	}
	if speccomment.Size(people) > roomForAuthors {
		people = maps.Clone(people)
		for id, p := range people {
			p.Picture = ""
			people[id] = p
		}
	}
	return people
}

// SyncTo pushes the threads that an instance may have of each repo it serves, right
// after it registers. An instance gets its repos' comments on connect without a
// separate fetch (the relay-not-mirror load path).
func (s *CommentService) SyncTo(ctx context.Context, inst Instance) {
	for _, repo := range inst.Manifest.Readable() {
		threads, err := s.store.ThreadsForRepo(ctx, tenantKey(inst.Principal), repo)
		if err != nil {
			s.log.WarnContext(ctx, "coordinator: comment sync query failed", "repo", repo, "err", err)
			continue
		}
		may := accessOf(inst.Principal, inst.Manifest, repo)
		var sent []speccomment.Thread
		for _, t := range threads {
			if !may.to(t) {
				continue
			}
			if t, fits := s.fit(ctx, t); fits {
				sent = append(sent, t)
			}
		}
		first := together(sent)
		events := []speccomment.Event{{Op: speccomment.OpSync, Threads: sent[:first], People: s.authors(ctx, sent[:first]...)}}
		for _, t := range sent[first:] { // each is added to what the instance has
			events = append(events, speccomment.Event{Op: speccomment.OpCreate, Thread: &t, People: s.authors(ctx, t)})
		}
		for _, ev := range events {
			ev.Type, ev.Repo = FrameSpecComment, repo
			if err := inst.Conn.Deliver(ev); err != nil {
				s.notSent(ctx, inst, err)
				break
			}
		}
	}
}

// together returns how many of the threads go into one frame.
func together(threads []speccomment.Thread) int {
	size := 0
	for i, t := range threads {
		if size += speccomment.Size(t) + len(","); size > speccomment.LargestThread {
			return i
		}
	}
	return len(threads)
}
