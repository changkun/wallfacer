// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// runsWith runs a script after the work has landed, with a file of variables, and returns what
// is left of what it prints.
func runsWith(t *testing.T, variables, script string) (hooks.Outcome, string, error) {
	t.Helper()
	repo := testrepo.New(t, "a.txt", "a\n")
	var out hooks.Output
	how, err := hooks.Hook{Run: testrepo.Command(t, repo, script), Variables: variables}.Exec(t.Context(),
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
func TestExec_KeepsSecretsOutOfTheOutput(t *testing.T) {
	t.Setenv("OF_THE_PERSON_TOKEN", "from-the-shell")
	t.Setenv("OF_THE_PERSON_PLACE", "in-the-shell")
	file := envFile(t, "# for the server\nexport DEPLOY_KEY=\"s3cret-long\"\nDEPLOY_KEY_2=s3cret-longer-still\nDEBUG=true\n")
	how, got, err := runsWith(t, file, strings.Join([]string{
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
	if how, got, _ = runsWith(t, file, `echo "with $DEPLOY_KEY"; exit 3`); how != hooks.Failed || got != "with •••" {
		t.Errorf("one that fails: %s with %q", how, got)
	}
}

// Without its variables a command does not run at all.
func TestExec_WithoutItsVariables(t *testing.T) {
	gone := filepath.Join(t.TempDir(), "gone.env")
	how, got, err := runsWith(t, gone, "echo it ran")
	if how != hooks.Impossible || got != "" || err == nil || !strings.Contains(err.Error(), "gone.env") {
		t.Errorf("%s with %q: %v", how, got, err)
	}
}

func TestTidy_AfterTheWorkHasLanded(t *testing.T) {
	full := filepath.Join(t.TempDir(), "a.env")
	got, err := hooks.Hooks{
		hooks.Landed:   {{Run: "a", Variables: " " + full + " "}, {Ask: "b", Changes: true, Minutes: 5, Variables: full}},
		hooks.Released: {{Run: "a", Variables: "~/a.env"}},
	}.Tidy()
	if err != nil {
		t.Fatal(err)
	}
	if first, second := got[hooks.Landed][0], got[hooks.Landed][1]; first.Variables != full || second.Variables != "" || second.Changes || second.Minutes != 0 {
		t.Errorf("%+v and %+v", first, second)
	}
	if got[hooks.Released][0].Variables != "~/a.env" {
		t.Errorf("%+v", got[hooks.Released][0])
	}
}
