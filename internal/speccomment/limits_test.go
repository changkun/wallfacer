// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speccomment_test

import (
	"errors"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/speccomment"
)

func threadOf(texts ...string) speccomment.Thread {
	t := speccomment.Thread{ID: "t", SpecPath: "specs/x.md", Anchor: speccomment.Anchor{ExactText: "Keep it small."}}
	for i, text := range texts {
		c := speccomment.Comment{ID: "c", ThreadID: "t", Body: text}
		if i > 0 {
			c.ParentID = "c"
		}
		t.Comments = append(t.Comments, c)
	}
	return t
}

// The lines count by all that they bring along, and a limit counts letters and not bytes.
func TestCanBegin(t *testing.T) {
	around := threadOf("Why?")
	around.Anchor.Prefix = strings.Repeat("a", speccomment.LargestThread)
	lines := threadOf("Why?")
	lines.Anchor.ExactText = strings.Repeat("<", speccomment.LongestLines+1)
	for name, c := range map[string]struct {
		thread speccomment.Thread
		want   error
	}{
		"as long as it can be": {threadOf(strings.Repeat("ü", speccomment.LongestText)), nil},
		"one letter more":      {threadOf(strings.Repeat("ü", speccomment.LongestText+1)), speccomment.ErrTextTooLong},
		"on many lines":        {lines, speccomment.ErrLinesTooLong},
		"beside a long line":   {around, speccomment.ErrLinesTooLong},
	} {
		if err := c.thread.CanBegin(); !errors.Is(err, c.want) {
			t.Errorf("a comment %s: %v, want %v", name, err, c.want)
		}
	}
}

// People leave room for agents. What is left becomes less with each answer, until there is none.
func TestAdmit_AnAgentHasTheLastWord(t *testing.T) {
	thread := threadOf("Why?")
	for {
		c, err := thread.Admit(speccomment.Comment{Body: strings.Repeat("a", 10_000)})
		if err != nil {
			if !errors.Is(err, speccomment.ErrThreadFull) {
				t.Fatal(err)
			}
			break
		}
		thread.Comments = append(thread.Comments, c)
	}
	people := len(thread.Comments)
	answer := strings.Repeat("Ü", 3*speccomment.LongestText)
	shortest := speccomment.LongestText
	for {
		c, err := thread.Admit(speccomment.Comment{Agent: true, Body: answer})
		if err != nil {
			if !errors.Is(err, speccomment.ErrThreadFull) {
				t.Fatal(err)
			}
			break
		}
		n := utf8.RuneCountInString(c.Body)
		if n > shortest || !c.Keeps(answer) || c.Keeps("Something else") || !strings.HasSuffix(c.Body, "too long.)") {
			t.Fatalf("an answer has %d letters after one of %d", n, shortest)
		}
		again, err := thread.Admit(c)
		if err != nil || again.Body != c.Body {
			t.Fatalf("an answer that was cut has %d letters when it is cut again (%v)", utf8.RuneCountInString(again.Body), err)
		}
		shortest = n
		thread.Comments = append(thread.Comments, c)
	}
	if len(thread.Comments) == people || shortest == speccomment.LongestText || !thread.Fits() {
		t.Errorf("there are %d answers after %d comments, the last of %d letters, and the thread fits: %v",
			len(thread.Comments)-people, people, shortest, thread.Fits())
	}
}

// What the coordinator adds to a comment has room as well, so no thread that was begun with a
// limit is ever cut.
func TestAdmit_LeavesRoomForWhatIsAdded(t *testing.T) {
	answer := speccomment.Comment{Agent: true, Body: strings.Repeat("a", speccomment.LongestText)}
	admits := func(n int) (speccomment.Thread, speccomment.Comment, bool) {
		thread := threadOf(strings.Repeat("a", n))
		c, err := thread.Admit(answer)
		return thread, c, err == nil && c.Body == answer.Body
	}
	least := sort.Search(speccomment.LargestThread, func(n int) bool { _, _, all := admits(n); return !all })
	thread, c, all := admits(least - 1)
	if !all {
		t.Fatalf("a thread of %d letters has no room for an answer", least-1)
	}
	c.ID, c.ThreadID, c.AuthorSub, c.CreatedAt = speccomment.NewID(), speccomment.NewID(), strings.Repeat("a", 100), time.Now()
	thread.Comments = append(thread.Comments, c)
	thread.Resolved, thread.ResolvedBy, thread.ResolvedAt = true, c.AuthorSub, c.CreatedAt
	if !thread.Fits() {
		t.Errorf("the thread has %d bytes with all that is added", speccomment.Size(thread))
	}
}

// Whoever cuts a thread to send it still has all of it.
func TestCut(t *testing.T) {
	long := strings.Repeat("a", speccomment.LargestThread)
	thread := threadOf("Why?", long, long)
	thread.Anchor.Suffix = long
	short, fits := thread.Cut()
	if !fits || !short.Fits() || short.Comments[0].Body != "Why?" || !short.Comments[1].Keeps(long) || short.Comments[1].Body == long {
		t.Errorf("the thread fits: %v, with a comment of %d letters", fits, len(short.Comments[1].Body))
	}
	if thread.Comments[1].Body != long || thread.Anchor.Suffix != long {
		t.Error("the thread itself was cut")
	}
	if _, fits := threadOf(strings.Split(strings.Repeat("a ", 20_000), " ")...).Cut(); fits {
		t.Error("a thread of 20,000 comments fits")
	}
}
