// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"errors"
	"os"
	"testing"
)

func TestIsDefaultThreadName(t *testing.T) {
	for _, name := range []string{"Chat 1", "Chat 42"} {
		if !IsDefaultThreadName(name) {
			t.Errorf("IsDefaultThreadName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"Auth refactor", "Chat", "Chatter 2", "My Chat 3"} {
		if IsDefaultThreadName(name) {
			t.Errorf("IsDefaultThreadName(%q) = true, want false", name)
		}
	}
}

func TestThreadManager_Delete(t *testing.T) {
	root := t.TempDir()
	tm, err := NewThreadManager(root)
	if err != nil {
		t.Fatalf("NewThreadManager: %v", err)
	}
	meta, err := tm.Create("Doomed", "", ResumeInfo{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	// Touch the conversation so the thread has an on-disk directory.
	cs, err := tm.Store(meta.ID)
	if err != nil {
		t.Fatalf("Store: %v", err)
	}
	if err := cs.AppendMessage(Message{Role: "user", Content: "hi"}); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	dir := tm.threadDir(meta.ID)
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("thread dir should exist: %v", err)
	}

	// A visible thread cannot be deleted.
	if err := tm.Delete(meta.ID); !errors.Is(err, ErrThreadNotArchived) {
		t.Fatalf("Delete(visible) = %v, want ErrThreadNotArchived", err)
	}

	if err := tm.Archive(meta.ID); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if err := tm.Delete(meta.ID); err != nil {
		t.Fatalf("Delete(archived): %v", err)
	}
	// Gone from the manifest (including the archived view) and from disk.
	for _, m := range tm.List(true) {
		if m.ID == meta.ID {
			t.Error("deleted thread still present in manifest")
		}
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("thread dir should be removed, stat err = %v", err)
	}
	// Deleting a missing thread reports not found.
	if err := tm.Delete("nope"); !errors.Is(err, ErrThreadNotFound) {
		t.Errorf("Delete(missing) = %v, want ErrThreadNotFound", err)
	}
}

func TestThreadManager_CreateRenameArchive(t *testing.T) {
	tm, err := NewThreadManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewThreadManager: %v", err)
	}
	if threads := tm.List(true); len(threads) != 0 || tm.ActiveID() != "" {
		t.Fatalf("a workspace in which nobody has written has the chats %+v", threads)
	}
	first, err := tm.Create("", "", ResumeInfo{})
	if err != nil || first.Name != "Chat 1" {
		t.Fatalf("the first chat is %+v (%v), want Chat 1", first, err)
	}

	meta, err := tm.Create("", "", ResumeInfo{})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if meta.Name != "Chat 2" {
		t.Errorf("expected auto-incremented name, got %q", meta.Name)
	}

	if err := tm.Rename(meta.ID, "Auth refactor"); err != nil {
		t.Fatalf("Rename: %v", err)
	}
	got, _ := tm.Meta(meta.ID)
	if got.Name != "Auth refactor" {
		t.Errorf("after rename: %q, want %q", got.Name, "Auth refactor")
	}

	if err := tm.Archive(meta.ID); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	visible := tm.List(false)
	if len(visible) != 1 || visible[0].ID != first.ID {
		t.Errorf("after archive, visible = %+v; want only the first", visible)
	}
	all := tm.List(true)
	if len(all) != 2 {
		t.Errorf("List(includeArchived=true) len = %d, want 2", len(all))
	}
	if err := tm.Unarchive(meta.ID); err != nil {
		t.Fatalf("Unarchive: %v", err)
	}
	if len(tm.List(false)) != 2 {
		t.Errorf("after unarchive, visible = %+v; want 2", tm.List(false))
	}
}

func TestThreadManager_SessionIsolation(t *testing.T) {
	tm, err := NewThreadManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewThreadManager: %v", err)
	}
	first, _ := tm.Create("A", "", ResumeInfo{})
	a := first.ID
	b, _ := tm.Create("B", "", ResumeInfo{})
	sa, err := tm.Store(a)
	if err != nil {
		t.Fatalf("Store(a): %v", err)
	}
	sb, err := tm.Store(b.ID)
	if err != nil {
		t.Fatalf("Store(b): %v", err)
	}
	if err := sa.SaveSession(ResumeInfo{SessionID: "sess-a"}); err != nil {
		t.Fatalf("SaveSession a: %v", err)
	}
	if err := sb.SaveSession(ResumeInfo{SessionID: "sess-b"}); err != nil {
		t.Fatalf("SaveSession b: %v", err)
	}
	ga, _ := sa.LoadSession()
	gb, _ := sb.LoadSession()
	if ga.SessionID != "sess-a" || gb.SessionID != "sess-b" {
		t.Errorf("session isolation broken: a=%q b=%q", ga.SessionID, gb.SessionID)
	}
}

func TestThreadManager_ActiveFallsBackWhenArchived(t *testing.T) {
	tm, err := NewThreadManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewThreadManager: %v", err)
	}
	first, _ := tm.Create("First", "", ResumeInfo{})
	second, _ := tm.Create("Second", "", ResumeInfo{})
	// Archive the active thread — manager should pick the next available
	// non-archived thread as the new active.
	if err := tm.Archive(first.ID); err != nil {
		t.Fatalf("Archive: %v", err)
	}
	if tm.ActiveID() != second.ID {
		t.Errorf("active after archive = %q, want %q", tm.ActiveID(), second.ID)
	}
}

func TestThreadManager_SetActiveID_RejectsArchived(t *testing.T) {
	tm, err := NewThreadManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	first, _ := tm.Create("A", "", ResumeInfo{})
	a := first.ID
	b, _ := tm.Create("B", "", ResumeInfo{})
	if err := tm.Archive(b.ID); err != nil {
		t.Fatal(err)
	}
	if err := tm.SetActiveID(b.ID); err == nil {
		t.Errorf("SetActiveID(archived) should return an error")
	}
	if tm.ActiveID() != a {
		t.Errorf("active should be unchanged: %q", tm.ActiveID())
	}
}

func TestThreadManager_Rename_UnknownID(t *testing.T) {
	tm, _ := NewThreadManager(t.TempDir())
	if err := tm.Rename("unknown-id", "foo"); err == nil {
		t.Error("Rename(unknown) should error")
	}
}

func TestParseChatN(t *testing.T) {
	cases := []struct {
		in string
		n  int
		ok bool
	}{
		{"Chat 1", 1, true},
		{"Chat 42", 42, true},
		{"Chat ", 0, false},
		{"Chat abc", 0, false},
		{"ChatZ", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		n, ok := parseChatN(c.in)
		if n != c.n || ok != c.ok {
			t.Errorf("parseChatN(%q) = (%d, %v); want (%d, %v)", c.in, n, ok, c.n, c.ok)
		}
	}
}
