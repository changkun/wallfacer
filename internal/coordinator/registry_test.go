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
	reg2 := r.Join(inst("i2", "bob", "org2", testRemote))
	if got := serving(r); got != 2 {
		t.Fatalf("%d instances after two joined", got)
	}
	r.LeaveRegistration(reg2)
	if got := r.InstancesForRemote(testRemote); len(got) != 1 || got[0].ID() != "i1" {
		t.Fatalf("instances after i2 left = %+v, want i1", got)
	}
	r.LeaveRegistration(Registration{InstanceID: "nonexistent"}) // no-op, no panic
	if got := serving(r); got != 1 {
		t.Fatalf("%d instances after an unknown one left, want 1", got)
	}
}

func TestRegistryReconnectReplacesSlot(t *testing.T) {
	// A restart reuses the persisted instance_id and must re-take the same slot,
	// not create a duplicate (no presence flap).
	r := NewRegistry()
	r.Join(inst("i1", "alice", "org1", testRemote))
	r.Join(inst("i1", "alice", "org1", testRemote)) // reconnect, same id
	if serving(r) != 1 {
		t.Fatalf("reconnect created a duplicate: %d instances, want 1", serving(r))
	}
}

func TestRegistryStaleLeaveDoesNotRemoveReplacement(t *testing.T) {
	r := NewRegistry()
	oldReg := r.Join(inst("i1", "alice", "org1", testRemote))
	newReg := r.Join(inst("i1", "alice", "org1", testRemote))

	r.LeaveRegistration(oldReg)
	if serving(r) != 1 {
		t.Fatalf("stale leave removed replacement: %d instances, want 1", serving(r))
	}

	r.LeaveRegistration(newReg)
	if serving(r) != 0 {
		t.Fatalf("current leave left instance registered: %d instances, want 0", serving(r))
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

func TestRegistryUpdateManifest(t *testing.T) {
	r := NewRegistry()
	reg := r.Join(inst("i1", "alice", "org1", "github.com/a/b"))
	// Workspace switch: now serving a different repo.
	r.UpdateManifest(reg, NewManifest("i1", "v",
		[]WorkspaceRef{{Remote: "github.com/x/y", Readable: true}}, []string{"presence"}))

	if got := len(r.InstancesForRemote("github.com/a/b")); got != 0 {
		t.Fatalf("old remote still present: %d", got)
	}
	if got := len(r.InstancesForRemote("github.com/x/y")); got != 1 {
		t.Fatalf("new remote = %d, want 1", got)
	}
	r.UpdateManifest(Registration{InstanceID: "unknown"}, Manifest{}) // no-op, no panic
}
