// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadUserAgents_ReadsValidYAML(t *testing.T) {
	dir := t.TempDir()
	yaml := `slug: impl-codex
title: Implementation (Codex)
description: Implementation pipeline pinned to Codex.
harness: codex
capabilities: [workspace.read, workspace.write]
multiturn: true
`
	if err := os.WriteFile(filepath.Join(dir, "impl-codex.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	roles, _, err := LoadUserAgents(dir)
	if err != nil {
		t.Fatalf("LoadUserAgents: %v", err)
	}
	if len(roles) != 1 {
		t.Fatalf("roles = %d, want 1", len(roles))
	}
	r := roles[0]
	if r.Slug != "impl-codex" || r.Harness != "codex" || !r.Multiturn {
		t.Errorf("role fields: got %+v", r)
	}
	if len(r.Capabilities) != 2 {
		t.Errorf("capabilities: got %v", r.Capabilities)
	}
}

func TestWriteAndDeleteUserAgent_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	role := Role{Slug: "test-agent", Title: "Test Agent", Harness: "claude"}
	if err := WriteUserAgent(dir, role); err != nil {
		t.Fatalf("WriteUserAgent: %v", err)
	}
	roles, _, err := LoadUserAgents(dir)
	if err != nil {
		t.Fatalf("LoadUserAgents: %v", err)
	}
	if len(roles) != 1 || roles[0].Slug != "test-agent" {
		t.Fatalf("roundtrip: got %v", roles)
	}
	if err := DeleteUserAgent(dir, "test-agent"); err != nil {
		t.Fatalf("DeleteUserAgent: %v", err)
	}
	// Second delete is idempotent.
	if err := DeleteUserAgent(dir, "test-agent"); err != nil {
		t.Errorf("second delete: %v", err)
	}
	roles, _, _ = LoadUserAgents(dir)
	if len(roles) != 0 {
		t.Errorf("post-delete: got %v", roles)
	}
}
