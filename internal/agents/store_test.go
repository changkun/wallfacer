// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agents

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadUserAgents_MissingDirIsNotError(t *testing.T) {
	roles, _, err := LoadUserAgents(filepath.Join(t.TempDir(), "does-not-exist"))
	if err != nil {
		t.Fatalf("LoadUserAgents: %v", err)
	}
	if len(roles) != 0 {
		t.Errorf("roles = %v, want empty", roles)
	}
}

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

func TestNewMergedRegistry_IncludesBuiltinAndUser(t *testing.T) {
	dir := t.TempDir()
	body := "slug: custom-one\ntitle: Custom One\nharness: codex\n"
	if err := os.WriteFile(filepath.Join(dir, "custom-one.yaml"), []byte(body), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	reg, err := NewMergedRegistry(dir)
	if err != nil {
		t.Fatalf("NewMergedRegistry: %v", err)
	}
	if _, ok := reg.Get("custom-one"); !ok {
		t.Error("expected custom-one in merged registry")
	}
	// Built-ins still present.
	for _, b := range BuiltinAgents {
		if _, ok := reg.Get(b.Slug); !ok {
			t.Errorf("built-in %q missing from merged registry", b.Slug)
		}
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

func TestIsBuiltin(t *testing.T) {
	if !IsBuiltin("impl") {
		t.Error("impl should be built-in")
	}
	if IsBuiltin("impl-codex") {
		t.Error("impl-codex should not be built-in")
	}
}
