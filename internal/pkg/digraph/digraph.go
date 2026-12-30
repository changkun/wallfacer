// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package digraph answers questions about things that point at others, such as specs and parts
// that wait for each other. A graph has the nodes that each node points at.
package digraph

import "slices"

// Reverse returns the graph with every edge turned around. A node of the graph that nothing
// points at is in it too.
func Reverse[Node comparable](edges map[Node][]Node) map[Node][]Node {
	turned := make(map[Node][]Node, len(edges))
	for from, all := range edges {
		if _, ok := turned[from]; !ok {
			turned[from] = nil
		}
		for _, to := range all {
			turned[to] = append(turned[to], from)
		}
	}
	return turned
}

// Reachable returns the nodes that a way leads to from start, without start itself.
func Reachable[Node comparable](edges map[Node][]Node, start Node) map[Node]bool {
	found := map[Node]bool{start: true}
	for next := []Node{start}; len(next) > 0; next = next[1:] {
		for _, to := range edges[next[0]] {
			if !found[to] {
				found[to] = true
				next = append(next, to)
			}
		}
	}
	delete(found, start)
	return found
}

// Cycles returns ways that end where they begin, such as a, b, a. There are none only when the
// graph has no cycle, but cycles that share nodes with one of them can be missing. Where a way
// begins is by chance.
func Cycles[Node comparable](edges map[Node][]Node) [][]Node {
	var (
		cycles [][]Node
		way    []Node // from where the search began to the node that it is at
		seen   = map[Node]bool{}
		visit  func(Node)
	)
	visit = func(node Node) {
		seen[node] = true
		way = append(way, node)
		for _, to := range edges[node] {
			if i := slices.Index(way, to); i >= 0 {
				cycles = append(cycles, append(slices.Clone(way[i:]), to))
			} else if !seen[to] {
				visit(to)
			}
		}
		way = way[:len(way)-1]
	}
	for node := range edges {
		if !seen[node] {
			visit(node)
		}
	}
	return cycles
}
