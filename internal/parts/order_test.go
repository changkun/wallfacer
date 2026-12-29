// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package parts_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/parts"
)

const oneAfterAnother = "No two parts can run at the same time. Do it yourself, or split it so that two can."

// run does the parts of a plan as they become free, by what each comes after. It reports whether
// some never begin, and whether two were free at the same time.
func run(after [][]bool) (stuck, two bool) {
	done := make([]bool, len(after))
	for {
		var free []int
		for i := range after {
			if !done[i] && !slices.ContainsFunc(numbers(after[i]), func(on int) bool { return !done[on] }) {
				free = append(free, i)
			}
		}
		if len(free) == 0 {
			return slices.Contains(done, false), two
		}
		two = two || len(free) > 1
		done[free[0]] = true
	}
}

func numbers(set []bool) (all []int) {
	for i, is := range set {
		if is {
			all = append(all, i)
		}
	}
	return all
}

// checkOrder compares what is said of a plan with what happens when it runs.
func checkOrder(t *testing.T, after [][]bool) {
	t.Helper()
	entries := make([]string, len(after))
	for i, on := range after {
		names := []string{}
		for _, n := range numbers(on) {
			names = append(names, fmt.Sprint("p", n))
		}
		entries[i] = changes(fmt.Sprint("p", i), names...)
	}
	_, mistakes := parts.Take(plan(entries...), lead())
	circle := slices.ContainsFunc(mistakes, func(m string) bool {
		return strings.HasSuffix(m, " wait for each other.") || strings.HasSuffix(m, " waits for itself.")
	})
	stuck, two := run(after)
	if circle != stuck {
		t.Errorf("%v: a circle was found: %v, parts never begin: %v (%q)", after, circle, stuck, mistakes)
	}
	if alone := slices.Contains(mistakes, oneAfterAnother); !stuck && alone == two {
		t.Errorf("%v: two at once: %v, and it says %q", after, two, mistakes)
	}
	if !stuck && two && len(mistakes) > 0 {
		t.Errorf("%v: refused with %q", after, mistakes)
	}
}

// TestTake_Order goes through every way in which up to three parts can wait for each other and
// for themselves, and through every one of four that do not wait for themselves.
func TestTake_Order(t *testing.T) {
	t.Parallel()
	for n := 1; n <= 4; n++ {
		var pairs [][2]int
		for i := range n {
			for j := range n {
				if i != j || n < 4 {
					pairs = append(pairs, [2]int{i, j})
				}
			}
		}
		for bits := range 1 << len(pairs) {
			after := make([][]bool, n)
			for i := range after {
				after[i] = make([]bool, n)
			}
			for at, p := range pairs {
				after[p[0]][p[1]] = bits>>at&1 == 1
			}
			checkOrder(t, after)
		}
	}
}

// TestTake_OrderOfMany takes larger plans, few of whose parts wait for each other, so that there
// are some with a circle and some without.
func TestTake_OrderOfMany(t *testing.T) {
	t.Parallel()
	random := rand.New(rand.NewPCG(1, 2))
	circles := 0
	for range 500 {
		after := make([][]bool, 5+random.IntN(parts.Most-4))
		for i := range after {
			after[i] = make([]bool, len(after))
			for j := range after {
				after[i][j] = i != j && random.IntN(len(after)) == 0
			}
		}
		if stuck, _ := run(after); stuck {
			circles++
		}
		checkOrder(t, after)
	}
	if circles < 50 || circles > 450 {
		t.Errorf("%d of 500 plans have a circle, which leaves too few of one kind", circles)
	}
}
