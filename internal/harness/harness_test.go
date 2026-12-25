// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"reflect"
	"testing"
)

// named is a harness that has only an ID.
type named struct {
	Harness
	id ID
}

func (n *named) ID() ID { return n.id }

func TestRegistry_RegisterAndLookup(t *testing.T) {
	prev := snapshotForTest()
	t.Cleanup(func() { restoreForTest(prev) })

	f := &named{id: Claude}
	Register(f)

	got, ok := Lookup(Claude)
	if !ok {
		t.Fatal("Lookup(Claude) = !ok")
	}
	if got != f {
		t.Errorf("Lookup returned a different instance")
	}

	if _, ok := Lookup(Codex); ok {
		t.Errorf("Lookup(Codex) = ok, want !ok")
	}
}

func TestRegistry_DuplicateRegisterPanics(t *testing.T) {
	prev := snapshotForTest()
	t.Cleanup(func() { restoreForTest(prev) })

	Register(&named{id: Claude})

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on duplicate Register")
		}
	}()
	Register(&named{id: Claude})
}

func TestRegistry_AllIsSorted(t *testing.T) {
	prev := snapshotForTest()
	t.Cleanup(func() { restoreForTest(prev) })

	Register(&named{id: Pi})
	Register(&named{id: Claude})
	Register(&named{id: Codex})

	got := All()
	want := []ID{Claude, Codex, Pi}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("All() = %v, want %v", got, want)
	}
}

func TestDefault(t *testing.T) {
	if got := Default(); got != Claude {
		t.Errorf("Default() = %q, want %q", got, Claude)
	}
}
