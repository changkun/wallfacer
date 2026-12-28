// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"encoding/json/v2"
	"errors"
	"testing"
	"testing/synctest"

	"latere.ai/x/pkg/pubsub"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/speccomment"
)

func frame(ev speccomment.Event) []byte {
	ev.Type = coordinator.FrameSpecComment
	b, _ := json.Marshal(ev, jsonopt.Write)
	return b
}

func TestCommentRelaySyncAndUpsert(t *testing.T) {
	t.Parallel()
	r := newCommentRelay(pubsub.NewHub[struct{}]())
	const repo = "github.com/acme/widgets"

	// A sync frame seeds the repo's thread set.
	r.HandleInbound(frame(speccomment.Event{Op: speccomment.OpSync, Repo: repo, Threads: []speccomment.Thread{
		{ID: "01A", OrgID: "o1", WorkspaceID: repo, SpecPath: "x.md", Status: speccomment.StatusActive},
		{ID: "01B", OrgID: "o1", WorkspaceID: repo, SpecPath: "x.md", Status: speccomment.StatusActive},
	}}))
	if got := r.ThreadsForRepo(repo); len(got) != 2 || got[0].ID != "01A" || got[1].ID != "01B" {
		t.Fatalf("after sync: %+v, want two sorted threads", got)
	}

	// A create frame upserts a single thread.
	r.HandleInbound(frame(speccomment.Event{Op: speccomment.OpCreate, Repo: repo, Thread: &speccomment.Thread{
		ID: "01C", OrgID: "o1", WorkspaceID: repo, SpecPath: "x.md", Status: speccomment.StatusActive,
	}}))
	if got := r.ThreadsForRepo(repo); len(got) != 3 || got[2].ID != "01C" {
		t.Fatalf("after create: %+v, want three threads", got)
	}

	// A resolve frame replaces the existing thread by id, not appends.
	r.HandleInbound(frame(speccomment.Event{Op: speccomment.OpResolve, Repo: repo, Thread: &speccomment.Thread{
		ID: "01A", OrgID: "o1", WorkspaceID: repo, SpecPath: "x.md", Status: speccomment.StatusResolved, Resolved: true,
	}}))
	got := r.ThreadsForRepo(repo)
	if len(got) != 3 {
		t.Fatalf("resolve changed thread count: %d, want 3", len(got))
	}
	if !got[0].Resolved || got[0].Status != speccomment.StatusResolved {
		t.Fatalf("resolve did not update thread 01A: %+v", got[0])
	}
}

func TestCommentRelaySubmitForwards(t *testing.T) {
	t.Parallel()
	r := newCommentRelay(pubsub.NewHub[struct{}]())

	// Without a send-up wired, Submit reports the coordinator unavailable.
	if err := r.Submit(speccomment.Event{Op: speccomment.OpCreate, Repo: "r"}); !errors.Is(err, ErrCoordinatorUnavailable) {
		t.Fatalf("Submit without sendUp = %v, want ErrCoordinatorUnavailable", err)
	}

	var sent speccomment.Event
	r.SetSendUp(func(ev speccomment.Event) error { sent = ev; return nil })
	if err := r.Submit(speccomment.Event{Op: speccomment.OpReply, Repo: "r"}); err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if sent.Op != speccomment.OpReply || sent.Type != coordinator.FrameSpecComment {
		t.Fatalf("forwarded event = %+v, want a reply tagged with the frame type", sent)
	}
}

func TestCommentRelay_Watch(t *testing.T) {
	t.Parallel()
	r := newCommentRelay(pubsub.NewHub[struct{}]())
	changed, stop := r.Watch()
	defer stop()
	for _, unusable := range []string{"{", `{"type":"presence"}`, `{"type":"spec-comment","threads":7}`} {
		r.HandleInbound([]byte(unusable))
	}
	if len(changed) != 0 {
		t.Error("it tells of frames that are not about comments")
	}
	for range 40 { // nobody listens, and it does not wait for them
		r.HandleInbound(frame(speccomment.Event{Op: speccomment.OpCreate, Repo: "r", Thread: &speccomment.Thread{ID: "z"}}))
	}
	if len(changed) != 1 || len(r.ThreadsForRepo("r")) != 1 {
		t.Errorf("it tells %d times of %+v", len(changed), r.ThreadsForRepo("r"))
	}
	<-changed
	r.Forget() // they were for another login
	if len(changed) != 1 || len(r.ThreadsForRepo("r")) != 0 {
		t.Errorf("it tells %d times of %+v", len(changed), r.ThreadsForRepo("r"))
	}
}

// A server that takes a comment and does not say so is not waited for forever.
func TestCommentRelay_NotConfirmed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newCommentRelay(pubsub.NewHub[struct{}]())
		sent := 0
		r.SetSendUp(func(speccomment.Event) error { sent++; return nil })
		never := func(speccomment.Thread) bool { return false }
		if _, err := r.Do(t.Context(), speccomment.Event{Repo: "r"}, never); !errors.Is(err, errNotConfirmed) || sent != 1 {
			t.Errorf("after %d frames, the answer is %v", sent, err)
		}
		gone, stop := context.WithCancel(t.Context())
		stop()
		if _, err := r.Do(gone, speccomment.Event{Repo: "r"}, never); !errors.Is(err, context.Canceled) {
			t.Errorf("without anybody who waits, the answer is %v", err)
		}
		r.HandleInbound(frame(speccomment.Event{Op: speccomment.OpSync, Repo: "r", Threads: []speccomment.Thread{{ID: "a"}}}))
		if got, err := r.Do(t.Context(), speccomment.Event{Repo: "r"}, func(t speccomment.Thread) bool { return t.ID == "a" }); got.ID != "a" || err != nil || sent != 2 {
			t.Errorf("for what is done already, %d frames were sent and the answer is %+v, %v", sent, got, err)
		}
	})
}
