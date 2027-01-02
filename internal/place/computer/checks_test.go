// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// check runs a hook in a repository of its own, with script as its command.
func check(ctx context.Context, t *testing.T, hook hooks.Hook, script string) (hooks.Outcome, string, error) {
	t.Helper()
	repo := testrepo.New(t, "app/src/a.txt", "a\n")
	hook.Run = testrepo.Command(t, repo, script)
	var out hooks.Output
	how, err := computer.New().Check(ctx, hook, hooks.Work{
		Task: "t-1", Moment: hooks.Landing, Folder: "/of/the/person", Copy: repo, Base: "b1", Commit: "c1",
	}, &out)
	return how, out.String(), err
}

func TestCheck_WhatACommandIsGiven(t *testing.T) {
	t.Setenv("WALLFACER_SERVER_API_KEY", "ours")
	t.Setenv("OF_THE_PERSON", "theirs")
	how, said, err := check(t.Context(), t, hooks.Hook{}, `echo "$WALLFACER_MOMENT|$WALLFACER_TASK|$WALLFACER_FOLDER|$WALLFACER_BASE|$WALLFACER_COMMIT"; `+
		`echo "[$WALLFACER_SERVER_API_KEY] $OF_THE_PERSON $NO_COLOR $GIT_TERMINAL_PROMPT"; printf '\033[31mred\033[0m\n'`)
	if want := "landing|t-1|/of/the/person|b1|c1\n[] theirs 1 0\nred"; how != hooks.Passed || err != nil || said != want {
		t.Errorf("%s, %v:\n%s\nwant\n%s", how, err, said, want)
	}
}

func TestCheck_RunsBelowTheRepository(t *testing.T) {
	repo := testrepo.New(t, "app/src/a.txt", "a\n")
	var out hooks.Output
	how, err := computer.New().Check(t.Context(), hooks.Hook{Run: "git rev-parse --show-prefix", Within: "app/src"}, hooks.Work{Copy: repo}, &out)
	if how != hooks.Passed || out.String() != "app/src/" {
		t.Errorf("%s, %v in %q", how, err, out.String())
	}
	how, err = computer.New().Check(t.Context(), hooks.Hook{Run: "git status", Within: "gone"}, hooks.Work{Copy: repo}, &out)
	if how != hooks.Impossible || !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "gone") {
		t.Errorf("in a folder that is not there: %s, %v", how, err)
	}
}

func TestCheck_HowARunEnds(t *testing.T) {
	late, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	stopped, stop := context.WithCancelCause(t.Context())
	stop(errors.New("taken out"))
	for name, c := range map[string]struct {
		ctx    context.Context
		script string
		want   hooks.Outcome
		says   string
	}{
		"passes":           {t.Context(), "echo fine", hooks.Passed, ""},
		"fails":            {t.Context(), "echo wrong; exit 3", hooks.Failed, "3"},
		"has no program":   {t.Context(), "exit 127", hooks.Impossible, "127"},
		"may not run it":   {t.Context(), "exit 126", hooks.Impossible, "126"},
		"takes too long":   {late, "sleep 60", hooks.Impossible, "deadline"},
		"is ended by hand": {stopped, "echo fine", hooks.Stopped, "taken out"},
	} {
		t.Run(name, func(t *testing.T) {
			how, said, err := check(c.ctx, t, hooks.Hook{}, c.script)
			if how != c.want {
				t.Errorf("%s, want %s (%v, %s)", how, c.want, err, said)
			}
			if (err == nil) != (c.says == "") || err != nil && !strings.Contains(err.Error(), c.says) {
				t.Errorf("error %v, want one with %q", err, c.says)
			}
		})
	}
}

// checksWith runs a script after the work has landed, with a file of variables, and returns what
// is left of what it prints.
func checksWith(t *testing.T, variables, script string) (hooks.Outcome, string, error) {
	t.Helper()
	repo := testrepo.New(t, "a.txt", "a\n")
	var out hooks.Output
	how, err := computer.New().Check(t.Context(), hooks.Hook{Run: testrepo.Command(t, repo, script), Variables: variables},
		hooks.Work{Moment: hooks.Landed, Copy: repo, Commit: "c1", Version: "v1.2.0"}, &out)
	return how, out.String(), err
}

func envFile(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "deploy.env")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// The command has the variables, and what it prints has none of their values, also when one
// comes in parts or begins like another one.
func TestCheck_KeepsSecretsOutOfTheOutput(t *testing.T) {
	t.Setenv("OF_THE_PERSON_TOKEN", "from-the-shell")
	t.Setenv("OF_THE_PERSON_PLACE", "in-the-shell")
	file := envFile(t, "# for the server\nexport DEPLOY_KEY=\"s3cret-long\"\nDEPLOY_KEY_2=s3cret-longer-still\nDEBUG=true\n")
	how, got, err := checksWith(t, file, strings.Join([]string{
		`test "$DEPLOY_KEY" = s3cret-long || exit 1`,
		`echo "$WALLFACER_VERSION: $DEPLOY_KEY,$DEPLOY_KEY_2;$DEPLOY_KEY-"`,
		`printf 's3cret'; sleep 0.1; printf -- '-lon'; sleep 0.1; printf 'g\n'`,
		`echo "$OF_THE_PERSON_TOKEN $OF_THE_PERSON_PLACE $DEBUG s3cret s3cres"`,
		`printf 's3cret-lon'`,
	}, "\n"))
	want := "v1.2.0: •••,•••;•••-\n•••\n••• in-the-shell true s3cret s3cres\ns3cret-lon"
	if how != hooks.Passed || err != nil || got != want {
		t.Errorf("%s, %v:\n%s\nwant\n%s", how, err, got, want)
	}
	if how, got, _ = checksWith(t, file, `echo "with $DEPLOY_KEY"; exit 3`); how != hooks.Failed || got != "with •••" {
		t.Errorf("one that fails: %s with %q", how, got)
	}
}

// Without its variables a command does not run at all.
func TestCheck_WithoutItsVariables(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone.env")
	how, got, err := checksWith(t, gone, "echo it ran")
	if how != hooks.Impossible || got != "" || err == nil || !strings.Contains(err.Error(), "gone.env") {
		t.Errorf("%s with %q: %v", how, got, err)
	}
}
