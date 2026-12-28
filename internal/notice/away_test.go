// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/notice"
)

// messenger notes when it was given what, and refuses with err.
type messenger struct {
	begun time.Time

	mu  sync.Mutex
	got []string // such as "2m0s A, B"
	err error
}

func (m *messenger) Send(_ context.Context, notices []notice.Notice) error {
	var titles []string
	for _, n := range notices {
		titles = append(titles, n.Title)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.got = append(m.got, fmt.Sprintf("%s %s", time.Since(m.begun), strings.Join(titles, ", ")))
	return m.err
}

func (m *messenger) refuse(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.err = err
}

// away runs fn with a crier whose person is told by m, in a time that passes only while
// everything waits.
func away(t *testing.T, fn func(c *notice.Crier, m *messenger)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		ctx, stop := context.WithCancel(t.Context())
		m := &messenger{begun: time.Now()}
		a := notice.NewAway(m)
		c := notice.NewCrier((&system{}).show)
		c.Follow(a)
		done := make(chan struct{})
		go func() { a.Run(ctx); close(done) }()
		fn(c, m)
		stop()
		<-done
	})
}

func (m *messenger) want(t *testing.T, want ...string) {
	t.Helper()
	synctest.Wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	if !reflect.DeepEqual(m.got, want) {
		t.Errorf("sent %q, want %q", m.got, want)
	}
	m.got = nil
}

func TestAway_SendsWhatNobodyHasSeen(t *testing.T) {
	away(t, func(c *notice.Crier, m *messenger) {
		say := func(title string) { c.Say(t.Context(), notice.Notice{Title: title}) }
		say("Nobody was here yet")
		m.want(t, "0s Nobody was here yet")

		c.Used()
		time.Sleep(time.Minute)
		say("Seen")
		c.Used()
		time.Sleep(10 * time.Minute)
		m.want(t)

		c.Used()
		time.Sleep(time.Minute) // 12 minutes after the begin
		say("They have just left")
		time.Sleep(30 * time.Second)
		say("Another one")
		m.want(t)
		time.Sleep(time.Hour)
		m.want(t, "13m0s They have just left, Another one")

		say("They are away")
		m.want(t, "1h12m30s They are away")
	})
}

func TestAway_TriesAgain(t *testing.T) {
	away(t, func(c *notice.Crier, m *messenger) {
		say := func(title string) { c.Say(t.Context(), notice.Notice{Title: title}) }
		m.refuse(errors.New("no network"))
		say("First")
		m.want(t, "0s First")
		time.Sleep(30 * time.Second)
		say("Second")
		m.want(t)
		time.Sleep(30 * time.Second)
		m.want(t, "1m0s First, Second")
		m.refuse(fmt.Errorf("too many: %w", notice.Later{After: 5 * time.Minute}))
		time.Sleep(time.Minute)
		m.want(t, "2m0s First, Second")
		m.refuse(nil)
		time.Sleep(4 * time.Minute)
		m.want(t)
		time.Sleep(time.Minute)
		m.want(t, "7m0s First, Second")

		// After an hour it is no news any more.
		m.refuse(errors.New("no network"))
		say("Old")
		time.Sleep(59*time.Minute + 30*time.Second)
		m.refuse(nil)
		say("New")
		time.Sleep(time.Minute)
		synctest.Wait()
		m.mu.Lock()
		defer m.mu.Unlock()
		if last := m.got[len(m.got)-1]; last != "1h7m0s New" {
			t.Errorf("sent %q at last, want what is new alone", last)
		}
	})
}

func TestAway_GivesUpWhatIsNotTaken(t *testing.T) {
	for _, err := range []error{notice.ErrNowhere, fmt.Errorf("the form: %w", notice.ErrRefused)} {
		away(t, func(c *notice.Crier, m *messenger) {
			m.refuse(err)
			c.Say(t.Context(), notice.Notice{Title: "Refused"})
			m.want(t, "0s Refused")
			time.Sleep(time.Hour)
			m.want(t)
		})
	}
}

// TestAway_KeepsTheLatest holds that a night without a network does not end in a message
// that is longer than Slack takes.
func TestAway_KeepsTheLatest(t *testing.T) {
	away(t, func(c *notice.Crier, m *messenger) {
		c.Used()
		var last []string
		for i := range 20 {
			title := fmt.Sprint(i)
			c.Say(t.Context(), notice.Notice{Title: title})
			if i >= 4 {
				last = append(last, title)
			}
		}
		time.Sleep(2 * time.Minute)
		m.want(t, "2m0s "+strings.Join(last, ", "))
	})
}

// TestCrierWithoutAway holds that nobody has to be told away from the computer.
func TestCrierWithoutAway(t *testing.T) {
	var s system
	c := notice.NewCrier(s.show)
	c.Say(t.Context(), notice.Notice{Title: "Only here"})
	c.Used()
	if len(s.shown) != 1 {
		t.Errorf("shown %q, want one", s.shown)
	}
}
