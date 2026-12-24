// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/speccomment"
)

var errStore = errors.New("store is down")

// scriptedStore answers reads and writes with fixed results and records what
// was written.
type scriptedStore struct {
	thread         speccomment.Thread
	found          bool
	getErr, putErr error
	repos          map[string][]speccomment.Thread // ThreadsForRepo; a missing repo is an error
	put            []speccomment.Thread
}

func (s *scriptedStore) ThreadsForRepo(_ context.Context, _, repo string) ([]speccomment.Thread, error) {
	if ts, ok := s.repos[repo]; ok {
		return ts, nil
	}
	return nil, errStore
}

func (s *scriptedStore) GetThread(context.Context, string, string) (speccomment.Thread, bool, error) {
	return s.thread, s.found, s.getErr
}

func (s *scriptedStore) PutThread(_ context.Context, t speccomment.Thread) error {
	if s.putErr != nil {
		return s.putErr
	}
	s.put = append(s.put, t)
	return nil
}

// refusingSender fails every frame and counts them.
type refusingSender struct{ tried int }

func (s *refusingSender) Send(any) error { s.tried++; return errors.New("socket is closed") }

var member = Principal{Sub: "u_1", OrgID: "org_1"}

func threadRef(id string) *speccomment.Thread { return &speccomment.Thread{ID: id} }

func replyTo(id, body string) speccomment.Event {
	return speccomment.Event{Op: speccomment.OpReply, Repo: testRepo, Comment: &speccomment.Comment{ThreadID: id, Body: body}}
}

func onThread(op, id string) speccomment.Event {
	return speccomment.Event{Op: op, Repo: testRepo, Thread: threadRef(id)}
}

// TestCoordinator_ApplyRefusesMalformedOps holds which ops are refused as
// malformed, and that nothing is stored or sent for them.
func TestCoordinator_ApplyRefusesMalformedOps(t *testing.T) {
	create := func(th *speccomment.Thread) speccomment.Event {
		return speccomment.Event{Op: speccomment.OpCreate, Repo: testRepo, Thread: th}
	}
	noRepo := createEvent("specs/x.md", "hi", "")
	noRepo.Repo = ""
	tests := []struct {
		name string
		p    Principal
		ev   speccomment.Event
		want string
	}{
		{"no repository", member, noRepo, "missing repo or principal"},
		{"no principal", Principal{OrgID: "org_1"}, createEvent("specs/x.md", "hi", ""), "missing repo or principal"},
		{"unknown op", member, speccomment.Event{Op: "delete", Repo: testRepo}, `unsupported op "delete"`},
		{"sync is not an instance's op", member, speccomment.Event{Op: speccomment.OpSync, Repo: testRepo}, "unsupported op"},
		{"create without a thread", member, create(nil), "spec_path"},
		{"create without a spec path", member, createEvent("", "hi", ""), "spec_path"},
		{"create without a comment", member, create(&speccomment.Thread{SpecPath: "specs/x.md"}), "root comment body"},
		{"create with an empty body", member, createEvent("specs/x.md", "", ""), "root comment body"},
		{"create with a reply only", member, create(&speccomment.Thread{SpecPath: "specs/x.md", Comments: []speccomment.Comment{{ParentID: "c", Body: "hi"}}}), "root comment body"},
		{"reply without a comment", member, speccomment.Event{Op: speccomment.OpReply, Repo: testRepo}, "thread_id and body"},
		{"reply without a thread", member, replyTo("", "hi"), "thread_id and body"},
		{"reply without a body", member, replyTo("t", ""), "thread_id and body"},
		{"reply to an unknown thread", member, replyTo("t", "hi"), "unknown thread"},
		{"resolve without a thread", member, speccomment.Event{Op: speccomment.OpResolve, Repo: testRepo}, "thread id"},
		{"reopen without an id", member, onThread(speccomment.OpReopen, ""), "thread id"},
		{"resolve an unknown thread", member, onThread(speccomment.OpResolve, "t"), "unknown thread"},
		{"outdated without a thread", member, speccomment.Event{Op: speccomment.OpOutdated, Repo: testRepo}, "thread id"},
		{"outdated without an id", member, onThread(speccomment.OpOutdated, ""), "thread id"},
		{"outdate an unknown thread", member, onThread(speccomment.OpOutdated, "t"), "unknown thread"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg, store := NewRegistry(), &scriptedStore{}
			sent := joinInst(reg, "inst_a", "u_1", "org_1")
			err := NewCommentService(store, reg).Apply(t.Context(), tt.p, tt.ev)
			if !errors.Is(err, errInvalid) || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error = %v, want an invalid op naming %q", err, tt.want)
			}
			if len(store.put) != 0 || len(sent.all()) != 0 {
				t.Errorf("stored %v and sent %v for a refused op", store.put, sent.all())
			}
		})
	}
}

// TestCoordinator_ApplyReportsStoreFailures holds that a failed read or write
// is returned as it is, and that no instance hears of the change.
func TestCoordinator_ApplyReportsStoreFailures(t *testing.T) {
	owned := speccomment.Thread{ID: "t", OrgID: "org_1", WorkspaceID: testRepo}
	ops := map[string]speccomment.Event{
		"create":   createEvent("specs/x.md", "hi", ""),
		"reply":    replyTo("t", "hi"),
		"resolve":  onThread(speccomment.OpResolve, "t"),
		"reopen":   onThread(speccomment.OpReopen, "t"),
		"outdated": onThread(speccomment.OpOutdated, "t"),
	}
	for name, ev := range ops {
		stores := map[string]*scriptedStore{"write fails": {thread: owned, found: true, putErr: errStore}}
		if name != "create" { // create reads nothing
			stores["read fails"] = &scriptedStore{thread: owned, found: true, getErr: errStore}
		}
		for failure, store := range stores {
			t.Run(name+", "+failure, func(t *testing.T) {
				reg := NewRegistry()
				sent := joinInst(reg, "inst_a", "u_1", "org_1")
				err := NewCommentService(store, reg).Apply(t.Context(), member, ev)
				if !errors.Is(err, errStore) || errors.Is(err, errInvalid) {
					t.Errorf("error = %v, want the store's own", err)
				}
				if len(store.put) != 0 || len(sent.all()) != 0 {
					t.Errorf("stored %v and sent %v although the store failed", store.put, sent.all())
				}
			})
		}
	}
}

// TestCoordinator_ApplyChecksTheThreadsTenant holds that a thread of another
// tenant is refused even when a store hands it out.
func TestCoordinator_ApplyChecksTheThreadsTenant(t *testing.T) {
	for _, op := range []string{speccomment.OpResolve, speccomment.OpReopen, speccomment.OpOutdated} {
		t.Run(op, func(t *testing.T) {
			store := &scriptedStore{found: true, thread: speccomment.Thread{ID: "t", OrgID: "org_2", WorkspaceID: testRepo}}
			err := NewCommentService(store, NewRegistry()).Apply(t.Context(), member, onThread(op, "t"))
			if err == nil || !strings.Contains(err.Error(), "not permitted") {
				t.Errorf("error = %v, want a refusal", err)
			}
			if len(store.put) != 0 {
				t.Errorf("stored %v for a refused op", store.put)
			}
		})
	}
}

// TestCoordinator_FanOutPassesABrokenInstance holds that an instance which
// cannot be reached neither fails the op nor keeps it from the others.
func TestCoordinator_FanOutPassesABrokenInstance(t *testing.T) {
	reg := NewRegistry()
	broken := &refusingSender{}
	for id, conn := range map[string]Sender{"inst_broken": broken, "inst_offline": nil} {
		reg.Join(Instance{
			Principal: member,
			Manifest:  NewManifest(id, "host", "dev", []WorkspaceRef{{Remote: testRepo}}, nil),
			Conn:      conn,
		})
	}
	healthy := joinInst(reg, "inst_ok", "u_2", "org_1")

	if err := NewCommentService(NewMemCommentStore(), reg).Apply(t.Context(), member, createEvent("specs/x.md", "hi", "")); err != nil {
		t.Fatalf("create: %v", err)
	}
	if got := len(healthy.opsFor(speccomment.OpCreate)); got != 1 {
		t.Errorf("the healthy instance got %d create frames, want 1", got)
	}
	if broken.tried != 1 {
		t.Errorf("the broken instance was tried %d times, want 1", broken.tried)
	}
}

// TestCoordinator_SyncSkipsWhatFails holds that the sync on connect sends the
// repositories it can read when another cannot be, and tries each repository
// when a send fails.
func TestCoordinator_SyncSkipsWhatFails(t *testing.T) {
	threads := []speccomment.Thread{{ID: "t1"}}
	svc := NewCommentService(&scriptedStore{repos: map[string][]speccomment.Thread{"r1": nil, "r3": threads}}, NewRegistry())
	served := Instance{
		Principal: member,
		Manifest:  NewManifest("inst_a", "host", "dev", []WorkspaceRef{{Remote: "r1"}, {Remote: "r2"}, {Remote: ""}, {Remote: "r3"}}, nil),
	}
	svc.SyncTo(t.Context(), served) // no connection: nothing to do

	sent := &captureSender{}
	served.Conn = sent
	svc.SyncTo(t.Context(), served)
	want := []speccomment.Event{
		{Type: FrameSpecComment, Op: speccomment.OpSync, Repo: "r1"},
		{Type: FrameSpecComment, Op: speccomment.OpSync, Repo: "r3", Threads: threads},
	}
	if got := sent.all(); !reflect.DeepEqual(got, want) {
		t.Errorf("frames = %+v\nwant     %+v", got, want)
	}

	broken := &refusingSender{}
	served.Conn = broken
	svc.SyncTo(t.Context(), served)
	if broken.tried != 2 {
		t.Errorf("tried %d frames on a failing connection, want one per readable repository", broken.tried)
	}
}
