// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// host counts the questions. Each takes a second.
type host struct {
	asked atomic.Int32
	last  atomic.Value // the pull requests of the last question
	err   error
}

func (h *host) State(ctx context.Context, _ github.Repo, _, _ string, pulls []string) (github.State, error) {
	n := h.asked.Add(1)
	h.last.Store(strings.Join(pulls, " "))
	select {
	case <-time.After(time.Second):
		return github.State{PullsTotal: int(n)}, h.err
	case <-ctx.Done():
		return github.State{}, ctx.Err()
	}
}

var main = shipping.Place{Repo: github.Repo{Owner: "octo", Name: "tally"}, Branch: "main"}

func TestManyPagesAskOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &host{}
		states := shipping.NewStates(h)
		var pages sync.WaitGroup
		for range 10 {
			pages.Go(func() {
				for range 4 { // two minutes with a page open
					if k := states.Get(t.Context(), main, "", nil, 30*time.Second); k.Err != nil || k.At.IsZero() {
						t.Errorf("known = %+v", k)
					}
					time.Sleep(30 * time.Second)
				}
			})
		}
		pages.Wait()
		if n := h.asked.Load(); n != 4 {
			t.Errorf("asked %d times", n)
		}
	})
}

func TestSomethingNewIsAskedForAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &host{}
		states := shipping.NewStates(h)
		get := func(tag string, pulls ...string) int {
			return states.Get(t.Context(), main, tag, pulls, time.Minute).State.PullsTotal
		}
		for i, c := range []struct {
			what string
			got  int
			want int
		}{
			{"the first time", get("v1.0.0", "b", "a"), 1},
			{"the same in another order", get("v1.0.0", "a", "b"), 1},
			{"fewer pull requests", get("v1.0.0", "a"), 1},
			{"another pull request", get("v1.0.0", "a", "c"), 2},
			{"a new release", get("v1.1.0", "a", "c"), 3},
		} {
			if c.got != c.want {
				t.Errorf("%d %s: the answer to question %d, want %d", i, c.what, c.got, c.want)
			}
		}
		states.Forget(main)
		if got := get("v1.1.0", "a", "c"); got != 4 {
			t.Errorf("after a change: the answer to question %d", got)
		}
	})
}

func TestAHostThatDoesNotAnswer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &host{}
		states := shipping.NewStates(h)
		get := func() shipping.Known { return states.Get(t.Context(), main, "", nil, 30*time.Second) }
		first := get()

		h.err = errors.New("no route to host")
		time.Sleep(time.Minute)
		k := get()
		if k.Err == nil || !k.At.Equal(first.At) || k.State.PullsTotal != 1 {
			t.Errorf("the state before is gone, or its age: %+v", k)
		}

		// GitHub says to wait for ten minutes.
		h.err = &github.APIError{StatusCode: 429, Again: time.Now().Add(10 * time.Minute)}
		time.Sleep(time.Minute)
		get()
		asked := h.asked.Load()
		for range 8 {
			time.Sleep(time.Minute)
			if k := get(); !errors.Is(k.Err, github.ErrRateLimited) {
				t.Errorf("err = %v", k.Err)
			}
		}
		if n := h.asked.Load(); n != asked {
			t.Errorf("asked %d times although it said to wait", n-asked)
		}
		h.err = nil
		time.Sleep(2 * time.Minute)
		if k := get(); k.Err != nil || !k.At.After(first.At) {
			t.Errorf("after the wait: %+v", k)
		}
	})
}

func TestAClosedPageDoesNotWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		states := shipping.NewStates(&host{})
		var first sync.WaitGroup
		first.Go(func() { states.Get(t.Context(), main, "", nil, time.Minute) })
		synctest.Wait()
		closed, end := context.WithCancel(t.Context())
		end()
		begin := time.Now()
		if k := states.Get(closed, main, "", nil, time.Minute); !k.At.IsZero() || time.Since(begin) != 0 {
			t.Errorf("waited %v for %+v", time.Since(begin), k)
		}
		first.Wait()
	})
}

// It would be in the log as a repository without a commit.
func TestAClosedPageSaysNothingAboutTheRepository(t *testing.T) {
	closed, end := context.WithCancel(t.Context())
	end()
	_, err := shipping.NewStates(&host{}).Read(closed, testrepo.New(t, "a.txt", "a"), nil, nil, time.Minute)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}

func TestTheAnswerIsForAllWhenTheFirstPageCloses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := &host{}
		states := shipping.NewStates(h)
		closing, end := context.WithCancel(t.Context())
		var first sync.WaitGroup
		first.Go(func() { states.Get(closing, main, "", nil, time.Minute) })
		synctest.Wait()
		end()
		if k := states.Get(t.Context(), main, "", nil, time.Minute); k.Err != nil || k.State.PullsTotal != 1 {
			t.Errorf("known = %+v", k)
		}
		first.Wait()
	})
}

// Whoever wants to know what waits does not ask for it: neither git nor the host.
func TestTheLastAnswerIsKept(t *testing.T) {
	repo := testrepo.New(t, "a.txt", "a")
	h := &host{}
	states := shipping.NewStates(h)
	if s, ok := states.Last(repo); ok {
		t.Errorf("before anybody has asked: %+v", s)
	}
	read, err := states.Read(t.Context(), repo, &shipping.Remote{Repo: main.Repo}, nil, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	gone, end := context.WithCancel(t.Context())
	end()
	if _, err := states.Read(gone, repo, nil, nil, 0); err == nil {
		t.Error("a page that is closed reads it")
	}
	last, ok := states.Last(repo)
	if !ok || !last.Known.At.Equal(read.Known.At) || last.Sent != read.Sent || h.asked.Load() != 1 {
		t.Errorf("last = %+v, want %+v; the host was asked %d times", last, read, h.asked.Load())
	}
}
