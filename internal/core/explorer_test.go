// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsWithinWorkspace_TraversalAttack(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	// Create a sibling directory to traverse into.
	sibling := t.TempDir()

	// Construct a path that tries to escape via ..
	attack := filepath.Join(ws, "..", filepath.Base(sibling))
	_, err := isWithinWorkspace(attack, ws)
	if err == nil {
		t.Error("expected error for traversal attack, got nil")
	}
}

func TestIsWithinWorkspace_SymlinkEscape(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	outside := t.TempDir()

	// Create a symlink inside ws that points outside.
	link := filepath.Join(ws, "escape")
	if err := os.Symlink(outside, link); err != nil {
		t.Skip("symlinks not supported on this platform")
	}

	_, err := isWithinWorkspace(link, ws)
	if err == nil {
		t.Error("expected error for symlink escape, got nil")
	}
}

func TestIsWithinWorkspace_SymlinkedRoot(t *testing.T) {
	t.Parallel()
	target, link := t.TempDir(), filepath.Join(t.TempDir(), "ws") // as macOS gives every t.TempDir below /tmp
	if err := os.Symlink(target, link); err != nil {
		t.Skip("symlinks not supported on this platform")
	}
	sub := filepath.Join(target, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	// The workspace is configured through the link; the request names the
	// real path, and vice versa. Both are the same directory.
	if _, err := isWithinWorkspace(sub, link); err != nil {
		t.Errorf("real path under linked workspace rejected: %v", err)
	}
	if _, err := isWithinWorkspace(filepath.Join(link, "sub"), target); err != nil {
		t.Errorf("linked path under real workspace rejected: %v", err)
	}
	if _, err := isWithinWorkspace(filepath.Join(target, "missing.txt"), link); err != nil {
		t.Errorf("missing real path under linked workspace rejected: %v", err)
	}
}

func TestIsWithinWorkspace_UnresolvableSymlinkRejected(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	target := filepath.Join(ws, "loop")
	if err := os.Symlink("loop", target); err != nil {
		t.Fatal(err)
	}
	if resolved, err := isWithinWorkspace(target, ws); err == nil || resolved != "" {
		t.Fatalf("symlink loop accepted: %q, %v", resolved, err)
	}
}
