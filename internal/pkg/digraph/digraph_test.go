// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package digraph_test

import (
	"maps"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/digraph"
)

type graph = map[string][]string

func TestReverse(t *testing.T) {
	for name, tc := range map[string]struct{ edges, want graph }{
		"nothing":                      {graph{}, graph{}},
		"one that nothing points at":   {graph{"a": {"b"}, "b": nil}, graph{"a": nil, "b": {"a"}}},
		"one that is only pointed at":  {graph{"a": {"b"}}, graph{"a": nil, "b": {"a"}}},
		"two that point at the same":   {graph{"a": {"c"}, "b": {"c"}}, graph{"a": nil, "b": nil, "c": {"a", "b"}}},
		"one that points at itself":    {graph{"a": {"a"}}, graph{"a": {"a"}}},
		"one that points at two":       {graph{"a": {"b", "c"}}, graph{"a": nil, "b": {"a"}, "c": {"a"}}},
		"two that point at each other": {graph{"a": {"b"}, "b": {"a"}}, graph{"a": {"b"}, "b": {"a"}}},
	} {
		got := digraph.Reverse(tc.edges)
		for _, to := range got {
			slices.Sort(to) // the order of a map is another one each time
		}
		if !maps.EqualFunc(got, tc.want, slices.Equal) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestReachable(t *testing.T) {
	for name, tc := range map[string]struct {
		edges graph
		want  []string
	}{
		"a node that nobody knows": {graph{"b": {"c"}}, nil},
		"a chain":                  {graph{"a": {"b"}, "b": {"c"}}, []string{"b", "c"}},
		"two ways to one node":     {graph{"a": {"b", "c"}, "b": {"d"}, "c": {"d"}}, []string{"b", "c", "d"}},
		"not what points at it":    {graph{"a": nil, "b": {"a"}}, nil},
		"not itself in a cycle":    {graph{"a": {"b"}, "b": {"c"}, "c": {"a"}}, []string{"b", "c"}},
	} {
		if got := slices.Sorted(maps.Keys(digraph.Reachable(tc.edges, "a"))); !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

func TestCycles(t *testing.T) {
	for name, tc := range map[string]struct {
		edges graph
		want  []string // the nodes of each cycle, sorted
	}{
		"a chain":                    {graph{"a": {"b"}, "b": {"c"}}, nil},
		"two ways to one node":       {graph{"a": {"b", "c"}, "b": {"d"}, "c": {"d"}}, nil},
		"a node that waits for self": {graph{"a": {"a"}}, []string{"a"}},
		"two nodes":                  {graph{"a": {"b"}, "b": {"a"}}, []string{"ab"}},
		"three nodes":                {graph{"a": {"b"}, "b": {"c"}, "c": {"a"}}, []string{"abc"}},
		"behind a node outside":      {graph{"x": {"a"}, "a": {"b"}, "b": {"a"}}, []string{"ab"}},
		"two apart":                  {graph{"a": {"b"}, "b": {"a"}, "c": {"d"}, "d": {"c"}}, []string{"ab", "cd"}},
	} {
		var got []string
		for _, way := range digraph.Cycles(tc.edges) {
			if way[0] != way[len(way)-1] {
				t.Errorf("%s: %v does not end where it begins", name, way)
			}
			for i, to := range way[1:] {
				if !slices.Contains(tc.edges[way[i]], to) {
					t.Errorf("%s: %v has a step from %s to %s that is not in the graph", name, way, way[i], to)
				}
			}
			nodes := slices.Sorted(slices.Values(way[1:]))
			var all string
			for _, n := range nodes {
				all += n
			}
			got = append(got, all)
		}
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: cycles of %v, want %v", name, got, tc.want)
		}
	}
}
