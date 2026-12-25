// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package client

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/joining"
)

func TestKept(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new") // before the first `wallfacer run`
	kept := In(filepath.Join(dir, ".env"))
	if _, joined, err := kept.Membership(); joined || err != nil {
		t.Fatalf("joined = %v, %v before anything was kept", joined, err)
	}
	want := Membership{Server: "https://wallfacer.example.com", Account: joining.Account{ID: "e-1", Computer: "laptop", PersonID: "p-1", Person: "Ada", Organization: "Acme"}}
	if err := kept.Save(want, "t-1"); err != nil {
		t.Fatal(err)
	}
	again := In(filepath.Join(dir, ".env"))
	if got, joined, err := again.Membership(); !joined || err != nil || got != want {
		t.Errorf("got %+v, %v, %v", got, joined, err)
	}
	if token, err := again.Token(); err != nil || token != "t-1" {
		t.Errorf("token = %q, %v", token, err)
	}

	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		info, err := f.Info()
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 && runtime.GOOS != "windows" {
			t.Errorf("%s has the mode %o; others can read it", f.Name(), mode)
		}
		text, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(text), "t-1") && f.Name() != "server.secret" {
			t.Errorf("the token is in %s as well", f.Name())
		}
	}

	if err := kept.Delete(); err != nil {
		t.Fatal(err)
	}
	if err := kept.Delete(); err != nil {
		t.Errorf("deleting it again: %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 0 {
		t.Errorf("left behind: %v, %v", files, err)
	}
}

func TestKept_ThatCannotBeRead(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "server.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, joined, err := In(filepath.Join(dir, ".env")).Membership(); joined || err == nil {
		t.Errorf("joined = %v, %v", joined, err)
	}
}
