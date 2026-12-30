// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

// TestOffers checks when an address is asked for its models, and that a slow one holds nobody up.
func TestOffers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var asked atomic.Int32
		var takes time.Duration
		var fails error
		o := &offers{ask: func(_ context.Context, address, key string) ([]string, error) {
			n := asked.Add(1)
			time.Sleep(takes)
			return []string{address + key, string('0' + rune(n))}, fails
		}}
		check := func(when string, access accountAccess, questions int32, want ...string) {
			t.Helper()
			began := time.Now()
			got := o.find(access)
			if took := time.Since(began); took > offersWait {
				t.Errorf("%s: it took %s", when, took)
			}
			synctest.Wait()
			if !slices.Equal(got, want) || asked.Load() != questions {
				t.Errorf("%s: %q after %d questions, want %q after %d", when, got, asked.Load(), want, questions)
			}
		}
		a, b := accountAccess{address: "a/", key: "1"}, accountAccess{address: "a/", key: "2"}
		check("without a key", accountAccess{address: "a/"}, 0)
		check("the first time", a, 1, "a/1", "1")
		check("again", a, 1, "a/1", "1")
		time.Sleep(offersHold + time.Second)
		check("after a while, while it is asked", a, 2, "a/1", "1")
		check("with the new answer", a, 2, "a/1", "2")
		check("with another key", b, 3, "a/2", "3")

		takes = time.Minute
		check("a slow address", a, 4)
		check("while it is still asked", a, 4)
		time.Sleep(takes)
		check("once it has answered", a, 4, "a/1", "4")

		takes, fails = 0, errors.New("no")
		check("without an answer", b, 5)
		check("not at once again", b, 5)
		time.Sleep(offersAgain + time.Second)
		fails = nil
		check("a minute later, while it is asked", b, 6)
		check("and then", b, 6, "a/2", "6")
	})
}
