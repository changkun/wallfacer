// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/coder/websocket"

	"latere.ai/x/wallfacer/internal/speccomment"
)

func replyFrame(to speccomment.Thread, c speccomment.Comment) speccomment.Event {
	c.ThreadID = to.ID
	return speccomment.Event{Type: FrameSpecComment, Op: speccomment.OpReply, Repo: to.WorkspaceID, Comment: &c}
}

// until sends a frame of a computer and then a new thread. It returns what everybody gets
// before that thread, so what a dropped frame leads to is empty.
func (s *still) until(from *websocket.Conn, frame speccomment.Event, everybody ...*websocket.Conn) (got []speccomment.Event) {
	s.Helper()
	writeFrame(s.T, from, frame)
	writeFrame(s.T, from, opOverTheWire(createEvent("specs/other.md", "and then", "")))
	for i, conn := range everybody {
		var events []speccomment.Event
		for {
			ev := readEvent(s.T, conn)
			if ev.Op == speccomment.OpCreate && ev.Thread.SpecPath == "specs/other.md" {
				break
			}
			events = append(events, ev)
		}
		if i > 0 && len(events) != len(got) {
			s.Fatalf("one computer gets %d frames and another %d", len(got), len(events))
		}
		got = events
	}
	return got
}

// A computer with an earlier version of Wallfacer has no limits. What it sends too much of does
// not go on, or not all of it, and everybody stays connected.
func TestCommentLimits_OfAThread(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStill(t)
		alice, bob := s.connect("alice"), s.connect("bob")
		readEvent(t, alice)
		readEvent(t, bob)

		tooLong := strings.Repeat("a", speccomment.LongestText+1)
		if got := s.until(alice, opOverTheWire(createEvent("specs/x.md", tooLong, "")), alice, bob); len(got) != 0 {
			t.Errorf("a comment that is too long leads to %+v", got)
		}
		lines := opOverTheWire(createEvent("specs/x.md", "hello", ""))
		lines.Thread.Anchor.ExactText = tooLong
		if got := s.until(alice, lines, alice, bob); len(got) != 0 {
			t.Errorf("a comment on too many lines leads to %+v", got)
		}

		thread := *s.until(alice, opOverTheWire(createEvent("specs/x.md", "hello", "")), alice, bob)[0].Thread
		if got := s.until(bob, replyFrame(thread, speccomment.Comment{Body: tooLong}), alice, bob); len(got) != 0 {
			t.Errorf("an answer that is too long leads to %+v", got)
		}
		long := strings.Repeat("<", speccomment.LongestText)
		for range 6 {
			for _, ev := range s.until(bob, replyFrame(thread, speccomment.Comment{Body: long}), alice, bob) {
				thread = *ev.Thread
			}
		}
		if n := len(thread.Comments); n != 4 { // 120,000 bytes each in a frame
			t.Errorf("a thread has %d comments that are as long as they can be", n)
		}

		// An agent still answers, with as much as there is room for.
		answer := speccomment.Comment{Agent: true, ParentID: thread.Comments[1].ID, Body: strings.Repeat("Because. ", 90_000)}
		got := s.until(bob, replyFrame(thread, answer), alice, bob)
		if len(got) != 1 {
			t.Fatalf("the answer of an agent leads to %d frames", len(got))
		}
		thread = *got[0].Thread
		last := thread.Comments[len(thread.Comments)-1]
		if !last.Agent || !strings.HasPrefix(last.Body, "Because. ") || !strings.HasSuffix(last.Body, "too long.)") || len(last.Body) > speccomment.LongestText {
			t.Errorf("the answer of an agent has %d letters and ends with %q", len(last.Body), last.Body[max(0, len(last.Body)-60):])
		}
		// An earlier version does not find it, and sends it again.
		if got := s.until(bob, replyFrame(thread, answer), alice, bob); len(got) != 0 {
			t.Errorf("the answer is there twice: %d comments", len(got[0].Thread.Comments))
		}
		// The agent of somebody else can say the same.
		if got := s.until(alice, replyFrame(thread, answer), alice, bob); len(got) != 1 || len(got[0].Thread.Comments) != len(thread.Comments)+1 {
			t.Errorf("the same answer of another agent leads to %d frames", len(got))
		}

		if !s.connected("alice") || !s.connected("bob") {
			t.Error("a computer is not connected any more")
		}
	})
}

// What was said before there were limits goes out as far as it can.
func TestCommentLimits_OfWhatIsThereAlready(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStill(t)
		put := func(id, text string, comments int) {
			th := speccomment.Thread{ID: id, OrgID: "org_1", WorkspaceID: testRepo, SpecPath: "specs/x.md", AuthorSub: "alice", Status: speccomment.StatusActive}
			th.Anchor.ExactText = text
			for i := range comments {
				th.Comments = append(th.Comments, speccomment.Comment{ID: fmt.Sprintf("%s-%d", id, i), ThreadID: id, AuthorSub: "alice", Body: text})
			}
			if err := s.store.PutThread(t.Context(), th); err != nil {
				t.Fatal(err)
			}
		}
		log := strings.Repeat("a line of a log\n", 40_000)
		put("long", log, 3)
		put("endless", "yes", 10_000)
		put("short", "hello", 1)

		alice, bob := s.connect("alice"), s.connect("bob")
		for _, conn := range []*websocket.Conn{alice, bob} {
			ev := readEvent(t, conn)
			var ids []string
			for _, th := range ev.Threads {
				ids = append(ids, th.ID)
			}
			slices.Sort(ids)
			if ev.Op != speccomment.OpSync || !slices.Equal(ids, []string{"long", "short"}) {
				t.Fatalf("after a connect there is %s of %v", ev.Op, ids)
			}
		}
		thread := speccomment.Thread{ID: "long", WorkspaceID: testRepo}
		for _, op := range []speccomment.Event{
			replyFrame(thread, speccomment.Comment{Body: "Is this still so?"}),
			{Type: FrameSpecComment, Op: speccomment.OpResolve, Repo: testRepo, Thread: &thread},
		} {
			got := s.until(alice, op, alice, bob)
			if len(got) != 1 {
				t.Fatalf("%s leads to %d frames", op.Op, len(got))
			}
			th := got[0].Thread
			if first := th.Comments[0].Body; len(th.Comments) != 4 || !strings.HasPrefix(first, "a line of a log\n") || !strings.HasSuffix(first, "too long.)") {
				t.Errorf("after %s there are %d comments, the first with %d letters", op.Op, len(th.Comments), len(first))
			}
		}
		thread.ID = "endless"
		if got := s.until(alice, speccomment.Event{Type: FrameSpecComment, Op: speccomment.OpResolve, Repo: testRepo, Thread: &thread}, alice, bob); len(got) != 0 {
			t.Errorf("a thread that does not go into a frame leads to %d of them", len(got))
		}
		if kept, _, err := s.store.GetThread(t.Context(), "org_1", "long"); err != nil || kept.Comments[0].Body != log || !kept.Resolved {
			t.Errorf("the store has %d letters of %d (%v)", len(kept.Comments[0].Body), len(log), err)
		}
	})
}

// A sign-in can give a picture as part of its address. The comments go out without it then, and
// when even the names are too much, that frame does not, and the connection stays.
func TestCommentLimits_OfTheAuthors(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newStill(t)
		name, picture := "Alice", strings.Repeat("a", LargestFrame)
		s.comments.People = func(context.Context, []string) (map[string]speccomment.Person, error) {
			return map[string]speccomment.Person{"alice": {Name: name, Picture: picture}}, nil
		}
		alice := s.connect("alice")
		readEvent(t, alice)
		writeFrame(t, alice, opOverTheWire(createEvent("specs/x.md", "hello", "")))
		if got := readEvent(t, alice); got.People["alice"] != (speccomment.Person{Name: "Alice"}) {
			t.Errorf("the author has a name of %d letters and a picture of %d", len(got.People["alice"].Name), len(got.People["alice"].Picture))
		}
		name = strings.Repeat("Alice", LargestFrame)
		writeFrame(t, alice, opOverTheWire(createEvent("specs/x.md", "hello again", "")))
		synctest.Wait()
		name = "Alice"
		writeFrame(t, alice, opOverTheWire(createEvent("specs/x.md", "one more", "")))
		if got := readEvent(t, alice); got.Thread.Comments[0].Body != "one more" {
			t.Errorf("after a frame that is too large there is %q", got.Thread.Comments[0].Body)
		}
	})
}
