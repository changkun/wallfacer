// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"testing"
	"testing/synctest"

	"latere.ai/x/wallfacer/internal/speccomment"
)

// interrupted is a store in which something else happens right after the next read.
type interrupted struct {
	CommentStore
	then func()
}

func (s *interrupted) happens() {
	if then := s.then; then != nil {
		s.then = nil
		go then()
		synctest.Wait() // it is done, or it waits for its turn
	}
}

func (s *interrupted) GetThread(ctx context.Context, org, id string) (speccomment.Thread, bool, error) {
	defer s.happens()
	return s.CommentStore.GetThread(ctx, org, id)
}

func (s *interrupted) ThreadsForRepo(ctx context.Context, org, repo string) ([]speccomment.Thread, error) {
	defer s.happens()
	return s.CommentStore.ThreadsForRepo(ctx, org, repo)
}

// shownBy is what an instance shows after some events: each brings the whole thread, and a
// list takes the place of all that it had.
func shownBy(events []speccomment.Event) map[string]speccomment.Thread {
	shown := map[string]speccomment.Thread{}
	for _, ev := range events {
		if ev.Op == speccomment.OpSync {
			clear(shown)
			for _, t := range ev.Threads {
				shown[t.ID] = t
			}
			continue
		}
		shown[ev.Thread.ID] = *ev.Thread
	}
	return shown
}

func TestComments_NothingIsLostWhenTwoThingsHappenAtOnce(t *testing.T) {
	for name, c := range map[string]struct {
		first, second func(id string) speccomment.Event
		comments      int
		resolved      bool
	}{
		"two answers": {
			func(id string) speccomment.Event { return replyTo(id, "one") },
			func(id string) speccomment.Event { return replyTo(id, "two") }, 3, false,
		},
		"an answer while it is resolved": {
			func(id string) speccomment.Event { return onThread(speccomment.OpResolve, id) },
			func(id string) speccomment.Event { return replyTo(id, "one more thing") }, 2, true,
		},
		"resolved during an answer": {
			func(id string) speccomment.Event { return replyTo(id, "one more thing") },
			func(id string) speccomment.Event { return onThread(speccomment.OpResolve, id) }, 2, true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, reg := &interrupted{CommentStore: NewMemCommentStore()}, NewRegistry()
				comments, bob := NewCommentService(store, reg), joinInst(reg, "bob", "u_2", member.OrgID)
				alice := Instance{Principal: member, Manifest: servingManifest(testRepo)}
				does := func(ev speccomment.Event) {
					if err := comments.Apply(t.Context(), alice, ev); err != nil {
						t.Errorf("%s: %v", ev.Op, err)
					}
				}
				does(createEvent("specs/x.md", "Is this right?", ""))
				id := bob.all()[0].Thread.ID

				store.then = func() { does(c.second(id)) }
				does(c.first(id))
				synctest.Wait()

				kept, _, err := store.CommentStore.GetThread(t.Context(), member.OrgID, id)
				if err != nil || len(kept.Comments) != c.comments || kept.Resolved != c.resolved {
					t.Errorf("the store has %+v (%v), want %d comments and resolved %v", kept, err, c.comments, c.resolved)
				}
				if shown := shownBy(bob.all())[id]; len(shown.Comments) != c.comments || shown.Resolved != c.resolved {
					t.Errorf("another computer shows %+v, want %d comments and resolved %v", shown, c.comments, c.resolved)
				}
			})
		})
	}
}

// The list that a computer gets when it connects is not older than a comment that it got
// before.
func TestComments_OneWrittenWhileAComputerConnectsIsShownThere(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, reg := &interrupted{CommentStore: NewMemCommentStore()}, NewRegistry()
		comments := NewCommentService(store, reg)
		alice := Instance{Principal: member, Manifest: servingManifest(testRepo)}
		begins := func(text string) {
			if err := comments.Apply(t.Context(), alice, createEvent("specs/x.md", text, "")); err != nil {
				t.Errorf("a comment: %v", err)
			}
		}
		begins("Written before")

		bob := joinInst(reg, "bob", "u_2", member.OrgID)
		store.then = func() { begins("Written at that moment") }
		comments.Registered(t.Context(), reg.InstancesForRemote(testRepo)[0], Manifest{})
		synctest.Wait()

		if shown := shownBy(bob.all()); len(shown) != 2 {
			t.Errorf("the computer shows %+v, want both comments", shown)
		}
	})
}
