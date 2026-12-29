// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

//go:build !windows

package programlogin_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/programlogin"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

func TestMain(m *testing.M) { os.Exit(testenv.RunIsolated(m)) }

// program writes a script in the place of the program of a harness.
func program(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func login(t *testing.T, id harness.ID) harness.Login {
	t.Helper()
	l, ok := harness.LoginOf(id)
	if !ok {
		t.Fatalf("%s does not sign in", id)
	}
	return l
}

func TestWhatAProgramHasOfItsOwn(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "of the shell")
	for name, c := range map[string]struct {
		id     harness.ID
		script string
		want   harness.Own
	}{
		"Claude Code, signed in": {harness.Claude, `echo '{"loggedIn":true,"authMethod":"claude.ai"}'`, harness.Own{Has: harness.OwnSignIn}},
		"Claude Code, who it is": {harness.Claude, `echo '{"loggedIn":true,"authMethod":"claude.ai","email":"mara@example.com","subscriptionType":"max"}'`,
			harness.Own{Has: harness.OwnSignIn, Email: "mara@example.com", Plan: "max"}},
		"Claude Code, a command":     {harness.Claude, `echo '{"loggedIn":true,"authMethod":"api_key_helper"}'`, harness.Own{Has: harness.OwnCommand}},
		"Claude Code, nobody":        {harness.Claude, `echo '{"loggedIn":false,"authMethod":"none"}'; exit 1`, harness.Own{}},
		"Claude Code, no answer":     {harness.Claude, `echo 'unknown command'`, harness.Own{}},
		"the key of the shell":       {harness.Claude, `[ -z "$ANTHROPIC_API_KEY" ] || echo '{"loggedIn":true,"authMethod":"api_key"}'`, harness.Own{}},
		"the arguments of the check": {harness.Claude, `[ "$*" = "auth status" ] && echo '{"loggedIn":true,"authMethod":"claude.ai"}'`, harness.Own{Has: harness.OwnSignIn}},
		"Codex, signed in":           {harness.Codex, `[ "$*" = "login status" ]`, harness.Own{Has: harness.OwnSignIn}},
		"Codex, nobody":              {harness.Codex, `exit 1`, harness.Own{}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := programlogin.Own(t.Context(), program(t, c.script), login(t, c.id)); got != c.want {
				t.Errorf("it has %+v, want %+v", got, c.want)
			}
		})
	}
}

// ends waits for the end of a sign-in and returns how it was.
func ends(t *testing.T, d *programlogin.Desk, id harness.ID) (programlogin.State, error) {
	t.Helper()
	testwait.Until(t, func() bool { state, _ := d.At(id); return state != programlogin.Waiting }, "the end of the sign-in")
	return d.At(id)
}

func TestASignInIsThatOfTheProgram(t *testing.T) {
	d := programlogin.NewDesk()
	defer d.Close()
	if state, err := d.At(harness.Claude); state != programlogin.None || err != nil {
		t.Fatalf("before a sign-in = %q, %v", state, err)
	}
	gate := filepath.Join(t.TempDir(), "signed in")
	bin := program(t, `[ "$*" = "auth login" ] || exit 2; until [ -e "`+gate+`" ]; do sleep 0.01; done`)
	done := make(chan struct{})
	if err := d.Start(t.Context(), harness.Claude, bin, login(t, harness.Claude), func() error { close(done); return nil }); err != nil {
		t.Fatal(err)
	}
	if state, _ := d.At(harness.Claude); state != programlogin.Waiting {
		t.Fatalf("while the person signs in = %q", state)
	}
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	<-done
	if state, err := ends(t, d, harness.Claude); state != programlogin.None || err != nil {
		t.Errorf("after the sign-in = %q, %v", state, err)
	}
}

func TestASignInThatDoesNotWork(t *testing.T) {
	d := programlogin.NewDesk()
	defer d.Close()
	l := login(t, harness.Codex)
	if err := d.Start(t.Context(), harness.Codex, program(t, "echo 'open https://example.com/?code=secret'; echo denied >&2; exit 3"), l, nil); err != nil {
		t.Fatal(err)
	}
	state, err := ends(t, d, harness.Codex)
	if state != programlogin.Failed || err == nil || !strings.Contains(err.Error(), "denied") || strings.Contains(err.Error(), "secret") {
		t.Errorf("a program that fails = %q, %v", state, err)
	}
	full := errors.New("the disk is full")
	if err := d.Start(t.Context(), harness.Codex, program(t, "exit 0"), l, func() error { return full }); err != nil {
		t.Fatal(err)
	}
	if state, err := ends(t, d, harness.Codex); state != programlogin.Failed || !errors.Is(err, full) {
		t.Errorf("a sign-in that is not kept = %q, %v", state, err)
	}
	if err := d.Start(t.Context(), harness.Codex, filepath.Join(t.TempDir(), "gone"), l, nil); err == nil {
		t.Error("a program that is not there was started")
	}
}

// A sign-in that is taken away leaves nothing behind, also when another one takes its place.
func TestASignInThatIsCancelled(t *testing.T) {
	d := programlogin.NewDesk()
	l := login(t, harness.Codex)
	waits := program(t, "sleep 600")
	never := func() error { t.Error("a sign-in that was taken away was completed"); return nil }
	for range 2 {
		if err := d.Start(t.Context(), harness.Codex, waits, l, never); err != nil {
			t.Fatal(err)
		}
	}
	d.Cancel(harness.Codex)
	if state, err := d.At(harness.Codex); state != programlogin.None || err != nil {
		t.Errorf("after it was taken away = %q, %v", state, err)
	}
	if err := d.Start(t.Context(), harness.Codex, waits, l, never); err != nil {
		t.Fatal(err)
	}
	d.Close() // ends it, and would wait for ten minutes otherwise
}
