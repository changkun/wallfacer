// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import "iter"

// Node is a spec document within the spec tree.
type Node struct {
	Key      string // its path, as "specs/..." with forward slashes
	Value    *Spec
	Children []*Node
	IsLeaf   bool // it has no children
	Depth    int  // how many specs it is below, 0 at the top
}

// Tree holds the complete spec tree built from the filesystem.
type Tree struct {
	Roots []*Node          // those at the top
	All   map[string]*Node // by key
	Errs  []error          // problems met while building; a *FileError names one file
}

func newTree() *Tree { return &Tree{All: map[string]*Node{}} }

// Add puts a spec below the one with the key parent, after its other children. It is at the top
// when parent is nil or no spec has that key.
func (t *Tree) Add(key string, s *Spec, parent *string) {
	node := &Node{Key: key, Value: s, IsLeaf: true}
	var above *Node
	if parent != nil {
		above = t.All[*parent]
	}
	if above == nil {
		t.Roots = append(t.Roots, node)
	} else {
		node.Depth = above.Depth + 1
		above.Children = append(above.Children, node)
		above.IsLeaf = false
	}
	t.All[key] = node
}

// Walk returns every spec, each in front of its children.
func (t *Tree) Walk() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		var from func([]*Node) bool
		from = func(nodes []*Node) bool {
			for _, n := range nodes {
				if !yield(n) || !from(n.Children) {
					return false
				}
			}
			return true
		}
		from(t.Roots)
	}
}
