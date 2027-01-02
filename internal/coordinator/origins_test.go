// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator_test

import (
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"latere.ai/x/wallfacer/internal/coordinator"
)

// Who asks every second has a folder looked at every ten minutes, also one without a remote.
func TestOrigins_AskOnceInAWhile(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		at, asked := map[string]string{"b": "example.com/acme/app", "a": "example.com/acme/app", "c": "example.com/acme/api"}, 0
		origins := coordinator.NewOrigins(func(folder string) string { asked++; return at[folder] })
		is := func(when string, times int, want []string, folders ...string) {
			t.Helper()
			if got := origins.OfAll(folders); !slices.Equal(got, want) || asked != times {
				t.Errorf("%s the repositories are %v after %d questions, want %v after %d", when, got, asked, want, times)
			}
		}
		is("at first", 3, []string{"example.com/acme/api", "example.com/acme/app"}, "a", "b", "c")
		is("with a folder without a remote", 4, nil, "a", "local", "c")
		at["a"], at["local"] = "example.com/acme/web", "example.com/acme/local"
		time.Sleep(10*time.Minute - time.Second)
		is("before ten minutes are over", 4, []string{"example.com/acme/app"}, "a")
		is("before ten minutes are over", 4, nil, "local")
		time.Sleep(time.Second)
		is("after ten minutes", 6, []string{"example.com/acme/local", "example.com/acme/web"}, "a", "local")
	})
}
