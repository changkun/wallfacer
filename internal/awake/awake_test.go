// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package awake

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type fakeHold struct{ ended chan struct{} }

func (h fakeHold) Ended() <-chan struct{} { return h.ended }
func (h fakeHold) Release()               { close(h.ended) }

// aComputer counts how often it was asked to stay awake, and can refuse.
type aComputer struct {
	*Keeper
	holds   []fakeHold
	asked   int
	refuses atomic.Bool
}

func newComputer() *aComputer {
	c := new(aComputer)
	c.Keeper = NewKeeper(func() (Hold, error) {
		c.asked++
		if c.refuses.Load() {
			return nil, errors.New("no bus")
		}
		c.holds = append(c.holds, fakeHold{make(chan struct{})})
		return c.holds[len(c.holds)-1], nil
	})
	return c
}

func (c *aComputer) keep(t *testing.T, when When, awake bool) {
	t.Helper()
	if err := c.Keep(when); err != nil || c.Awake() != awake {
		t.Fatalf("Keep(%s): awake %v, %v; want awake %v", when, c.Awake(), err, awake)
	}
}

func TestKeeper_AlwaysAndNever(t *testing.T) {
	t.Parallel()
	c := newComputer()
	c.keep(t, Never, false)
	c.keep(t, Always, true)
	c.keep(t, Always, true)
	if len(c.holds) != 1 {
		t.Fatalf("%d holds for one wish", len(c.holds))
	}
	c.keep(t, WhileWorking, false)
	c.keep(t, Always, true)
	c.holds[1].Release() // by somebody else
	if c.Awake() {
		t.Error("the computer is called awake after what kept it so has ended")
	}
	c.keep(t, Always, true)
	if len(c.holds) != 3 {
		t.Errorf("%d holds, want a third after the second has ended", len(c.holds))
	}
	c.keep(t, Never, false)
}

func TestKeeper_FollowsTheAgents(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newComputer()
		var works atomic.Bool
		c.keep(t, WhileWorking, false)
		ctx, stop := context.WithCancel(t.Context())
		go c.Follow(ctx, works.Load)
		after := func(what string, wait time.Duration, awake bool) {
			t.Helper()
			time.Sleep(wait)
			synctest.Wait()
			if c.Awake() != awake {
				t.Errorf("%s: awake %v, want %v", what, c.Awake(), awake)
			}
		}
		after("nothing runs", time.Hour, false)
		works.Store(true)
		after("an agent runs", lookEvery, true)
		after("it runs on", 5*time.Hour, true)
		works.Store(false)
		after("the next step of the task is about to begin", between-lookEvery, true)
		after("nothing has followed", 2*lookEvery, false)
		if c.asked != 1 {
			t.Errorf("the computer was asked %d times for one piece of work", c.asked)
		}

		works.Store(true)
		after("another one runs", lookEvery, true)
		c.holds[1].Release() // by somebody else
		after("what kept it awake was ended", lookEvery, true)
		c.keep(t, Never, false)
		after("it is not to be kept awake", time.Hour, false)
		c.keep(t, WhileWorking, true)
		stop()
	})
}

func TestKeeper_AsksOnceWhereItIsRefused(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		c := newComputer()
		c.refuses.Store(true)
		c.keep(t, WhileWorking, false)
		var works atomic.Bool
		works.Store(true)
		ctx, stop := context.WithCancel(t.Context())
		go c.Follow(ctx, works.Load)
		time.Sleep(time.Hour)
		synctest.Wait()
		if c.asked != 1 {
			t.Errorf("asked %d times during one piece of work", c.asked)
		}
		works.Store(false)
		time.Sleep(between + lookEvery)
		synctest.Wait()
		c.refuses.Store(false)
		works.Store(true)
		time.Sleep(2 * lookEvery)
		synctest.Wait()
		if !c.Awake() {
			t.Error("it is not asked again for the next work")
		}
		stop()
	})
}

func TestKeeper_WhereNothingCan(t *testing.T) {
	t.Parallel()
	refused := errors.New("refused")
	for name, tc := range map[string]struct {
		k    *Keeper
		want error
	}{
		"nothing is there": {new(Keeper), ErrNotHere},
		"it is refused":    {NewKeeper(func() (Hold, error) { return nil, refused }), refused},
	} {
		if err := tc.k.Keep(Always); !errors.Is(err, tc.want) || tc.k.Awake() {
			t.Errorf("%s: %v, awake %v", name, err, tc.k.Awake())
		}
		for _, when := range []When{WhileWorking, Never} {
			if err := tc.k.Keep(when); err != nil {
				t.Errorf("%s, and it is only kept awake %s: %v", name, when, err)
			}
		}
	}
}

func TestWhen_KnowsItsValues(t *testing.T) {
	t.Parallel()
	for text, ok := range map[string]bool{`"working"`: true, `"always"`: true, `"never"`: true, `""`: false, `"often"`: false, `true`: false} {
		var when When
		if err := json.Unmarshal([]byte(text), &when); (err == nil) != ok {
			t.Errorf("%s: %q, %v", text, when, err)
		}
	}
}
