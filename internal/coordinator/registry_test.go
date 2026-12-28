// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package coordinator

import (
	"testing"
)

func inst(id, sub, org string, remotes ...string) Instance {
	ws := make([]WorkspaceRef, len(remotes))
	for i, r := range remotes {
		ws[i] = WorkspaceRef{Remote: r, Readable: true}
	}
	return Instance{
		Principal: Principal{Sub: sub, OrgID: org},
		Manifest:  NewManifest(id, "v", ws, []string{"presence"}),
	}
}

func TestRegistryJoinAndLeave(t *testing.T) {
	r := NewRegistry()
	r.Join(inst("i1", "alice", "org1", testRemote))
	second := r.Join(inst("i2", "bob", "org2", testRemote))
	if got := serving(r); got != 2 {
		t.Fatalf("%d instances after two joined", got)
	}
	r.Leave(second)
	if got := r.InstancesForRemote(testRemote); len(got) != 1 || got[0].ID() != "i1" {
		t.Fatalf("instances after i2 left = %+v, want i1", got)
	}
	r.UpdateManifest(second)
	r.Leave(second)
	if got := serving(r); got != 1 {
		t.Fatalf("%d instances after one has left twice, want 1", got)
	}
}

// The old connection of a computer that was restarted ends some time after the new one has
// begun, and takes nothing of it along.
func TestRegistryKeepsEachConnectionOfAnInstance(t *testing.T) {
	r := NewRegistry()
	old := r.Join(inst("i1", "alice", "org1", testRemote))
	now := r.Join(inst("i1", "alice", "org1", testRemote))
	if serving(r) != 2 {
		t.Fatalf("%d connections, want both", serving(r))
	}
	r.Leave(old)
	if serving(r) != 1 {
		t.Fatalf("%d connections after the old one has ended, want the new one", serving(r))
	}
	r.Leave(now)
	if serving(r) != 0 {
		t.Fatalf("%d connections after both have ended", serving(r))
	}
}

func TestRegistryInstancesForRemote(t *testing.T) {
	r := NewRegistry()
	r.Join(inst("i1", "alice", "org1", "github.com/a/b"))
	r.Join(inst("i2", "bob", "org1", "github.com/a/b", "github.com/c/d"))
	r.Join(inst("i3", "carol", "org1", "github.com/c/d"))

	if got := len(r.InstancesForRemote("github.com/a/b")); got != 2 {
		t.Fatalf("a/b instances = %d, want 2", got)
	}
	if got := len(r.InstancesForRemote("github.com/c/d")); got != 2 {
		t.Fatalf("c/d instances = %d, want 2", got)
	}
	if got := len(r.InstancesForRemote("github.com/none")); got != 0 {
		t.Fatalf("none instances = %d, want 0", got)
	}
}
