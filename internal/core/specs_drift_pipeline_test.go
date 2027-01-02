// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/runner/runnertest"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// funcTester is a drift tester that runs a function.
type funcTester func(spec.DriftTestInput) (spec.DriftVerdict, error)

func (f funcTester) AssessDrift(_ context.Context, in spec.DriftTestInput) (spec.DriftVerdict, error) {
	return f(in)
}

var (
	driftFree  = spec.DriftVerdict{Criteria: spec.DriftCriteria{Satisfied: 1, Total: 1}}
	driftLarge = spec.DriftVerdict{Missing: []string{"core.go"}}
)

const driftSource = "specs/local/source.md"

// writeDriftSource writes the validated source spec into a workspace.
func writeDriftSource(t *testing.T, ws string) {
	t.Helper()
	spectest.WriteSpec(t, ws, "local/source.md", "validated", "Source.", nil, []string{"internal/x/"})
}

// newDriftWorkspace returns a git workspace with the source spec committed.
func newDriftWorkspace(t *testing.T) string {
	t.Helper()
	ws := spectest.Repo(t)
	writeDriftSource(t, ws)
	testrepo.Git(t, ws, "add", "specs/")
	testrepo.Git(t, ws, "commit", "-m", "seed specs")
	return ws
}

// completeTask fires the completion hook for the source spec's task.
func completeTask(ws string, tester spec.DriftTester, base, tip string) {
	SpecCompletionHook(func() []spec.Place { return spectest.In(ws) }, tester)(store.Task{
		SpecSourcePath:   driftSource,
		BaseCommitHashes: map[string]string{ws: base},
		CommitHashes:     map[string]string{ws: tip},
	})
}

// TestDriftRoute_TesterSeesTheTaskChanges gives the tester the diff of the
// task's commits, while the spec is in testing and names the commit range.
func TestDriftRoute_TesterSeesTheTaskChanges(t *testing.T) {
	t.Parallel()
	ws := newDriftWorkspace(t)
	base := testrepo.Git(t, ws, "rev-parse", "HEAD")
	spectest.Write(t, ws, "internal/x/a.go", "package x\n")
	spectest.Write(t, ws, "internal/x/größe.go", "package x\n")
	testrepo.Git(t, ws, "add", ".")
	testrepo.Git(t, ws, "commit", "-m", "implement")
	tip := testrepo.Git(t, ws, "rev-parse", "HEAD")

	var got spec.DriftTestInput
	completeTask(ws, funcTester(func(in spec.DriftTestInput) (spec.DriftVerdict, error) {
		got = in
		s := spectest.Parse(t, ws, driftSource)
		if s.Status != spec.StatusTesting || s.ImplementationCommit == nil || *s.ImplementationCommit != base+".."+tip {
			t.Errorf("spec during the test: status %q, commits %v; want testing %s..%s", s.Status, s.ImplementationCommit, base, tip)
		}
		return driftFree, nil
	}), base, tip)

	if want := []string{"internal/x/a.go", "internal/x/größe.go"}; !slices.Equal(got.ChangedFiles, want) {
		t.Errorf("changed files = %v, want %v", got.ChangedFiles, want)
	}
	if !strings.Contains(got.Diff, "+package x") {
		t.Errorf("tester input = %+v, want the diff of the source spec", got)
	}
	if status := spectest.Status(t, ws, driftSource); status != spec.StatusComplete {
		t.Errorf("status = %q, want complete", status)
	}
}

// TestDriftRoute_VerdictWithoutCommit applies the outcome to the file when git
// refuses to commit.
func TestDriftRoute_VerdictWithoutCommit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		verdict spec.DriftVerdict
		err     error
		status  spec.Status
	}{
		{"no drift", driftFree, nil, spec.StatusComplete},
		{"tester failed", spec.DriftVerdict{}, errors.New("no answer"), spec.StatusTesting},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := newDriftWorkspace(t)
			spectest.Write(t, ws, ".git/index.lock", "")
			completeTask(ws, stubTester{verdict: tc.verdict, err: tc.err}, "HEAD", "HEAD")
			s := spectest.Parse(t, ws, driftSource)
			if s.Status != tc.status {
				t.Errorf("status = %q, want %q", s.Status, tc.status)
			}
			if pending := s.TestingPending != nil && strings.Contains(*s.TestingPending, "no answer"); pending != (tc.err != nil) {
				t.Errorf("testing_pending = %v, want the tester's error only when it failed", s.TestingPending)
			}
			if got := testrepo.Git(t, ws, "log", "-1", "--format=%s"); got != "seed specs" {
				t.Errorf("last commit = %q, want none added", got)
			}
		})
	}
}

// TestDriftRoute_SpecThatCannotBeWritten leaves the spec in the last state that
// was written when its folder turns read-only before or during the test.
func TestDriftRoute_SpecThatCannotBeWritten(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		during  bool // the folder turns read-only while the tester runs
		testErr error
		want    spec.Status
		tested  bool
	}{
		{"before the test", false, nil, spec.StatusValidated, false},
		{"before the verdict", true, nil, spec.StatusTesting, true},
		{"before the tester's error", true, errors.New("no answer"), spec.StatusTesting, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			writeDriftSource(t, ws)
			dir := filepath.Join(ws, "specs", "local")
			testenv.MakeReadOnly(t, dir)
			if tc.during {
				if err := os.Chmod(dir, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			tested := false
			completeTask(ws, funcTester(func(spec.DriftTestInput) (spec.DriftVerdict, error) {
				tested = true
				if err := os.Chmod(dir, 0o555); err != nil {
					t.Error(err)
				}
				return driftFree, tc.testErr
			}), "HEAD", "HEAD")
			s := spectest.Parse(t, ws, driftSource)
			if s.Status != tc.want || s.TestingPending != nil || tested != tc.tested {
				t.Errorf("status %q, pending %v, tested %v; want %q, none, %v", s.Status, s.TestingPending, tested, tc.want, tc.tested)
			}
		})
	}
}

// TestDriftRoute_DependentThatCannotBeWritten marks the source stale although
// one of the specs that depend on it cannot be rewritten.
func TestDriftRoute_DependentThatCannotBeWritten(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeDriftSource(t, ws)
	spectest.WriteSpec(t, ws, "other/dep.md", "validated", "Dep.", []string{driftSource}, nil)
	testenv.MakeReadOnly(t, filepath.Join(ws, "specs", "other"))
	completeTask(ws, stubTester{verdict: driftLarge}, "HEAD", "HEAD")
	if got := spectest.Status(t, ws, driftSource); got != spec.StatusStale {
		t.Errorf("source status = %q, want stale", got)
	}
	if got := spectest.Status(t, ws, "specs/other/dep.md"); got != spec.StatusValidated {
		t.Errorf("dependent status = %q, want it unchanged", got)
	}
}

// TestDriftRoute_UnparseableSpec does not test a spec that cannot be read.
func TestDriftRoute_UnparseableSpec(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeDriftSource(t, ws)
	const broken = "---\nstatus: [\n---\n" // the frontmatter is not valid YAML
	spectest.Write(t, ws, driftSource, broken)
	completeTask(ws, funcTester(func(spec.DriftTestInput) (spec.DriftVerdict, error) {
		t.Error("the tester was asked about a spec that does not parse")
		return driftFree, nil
	}), "HEAD", "HEAD")
	if raw, _ := os.ReadFile(filepath.Join(ws, filepath.FromSlash(driftSource))); string(raw) != broken {
		t.Errorf("the file was rewritten to %q", raw)
	}
}

// TestDriftRoute_WithoutTester completes the spec, and leaves one alone that
// cannot be written.
func TestDriftRoute_WithoutTester(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	writeDriftSource(t, ws)
	completeTask(ws, nil, "", "")
	if got := spectest.Status(t, ws, driftSource); got != spec.StatusComplete {
		t.Errorf("status = %q, want complete", got)
	}
	writeDriftSource(t, ws)
	testenv.MakeReadOnly(t, filepath.Join(ws, "specs", "local"))
	completeTask(ws, nil, "", "")
	if got := spectest.Status(t, ws, driftSource); got != spec.StatusValidated {
		t.Errorf("status = %q, want it unchanged", got)
	}
}

// TestDriftRoute_SwitchedByEnvironment has a tester only when the environment
// asks for it.
func TestDriftRoute_SwitchedByEnvironment(t *testing.T) {
	for _, tc := range []struct {
		value string
		want  bool
	}{{"", false}, {"0", false}, {" TRUE ", true}, {"on", true}} {
		t.Setenv("WALLFACER_DRIFT_TESTER", tc.value)
		if got := NewDriftTester(&runnertest.MockRunner{}) != nil; got != tc.want {
			t.Errorf("WALLFACER_DRIFT_TESTER=%q: tester = %v, want %v", tc.value, got, tc.want)
		}
	}
}

// TestSpecRows_FollowTheDriftCheck lets a task land whose changes differ much from its spec. The
// rows follow into the test and out of it, with that of the spec that depends on it.
func TestSpecRows_FollowTheDriftCheck(t *testing.T) {
	t.Parallel()
	const dependent = "specs/local/dep.md"
	ws := newDriftWorkspace(t)
	spectest.WriteSpec(t, ws, "local/dep.md", "validated", "Dep.", []string{driftSource}, nil)
	spectest.Write(t, ws, "specs/README.md", spectest.Roadmap(driftSource, "Validated", dependent, "Validated"))
	testrepo.Git(t, ws, "add", "specs/")
	testrepo.Git(t, ws, "commit", "-m", "a roadmap")

	wantRoadmap := func(when string, pathsAndStatuses ...string) {
		t.Helper()
		if got, want := spectest.Read(t, ws, "specs/README.md"), spectest.Roadmap(pathsAndStatuses...); got != want {
			t.Errorf("%s, the roadmap is\n%s\nwant\n%s", when, got, want)
		}
	}
	completeTask(ws, funcTester(func(spec.DriftTestInput) (spec.DriftVerdict, error) {
		wantRoadmap("in the test", driftSource, "Testing", dependent, "Validated")
		return driftLarge, nil
	}), "HEAD", "HEAD")
	wantRoadmap("after the verdict", driftSource, "Stale", dependent, "Stale")
	if got := testrepo.Git(t, ws, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q, want nothing to commit", got)
	}
	if got := testrepo.Git(t, ws, "show", "--name-only", "--format=", "HEAD"); got != "specs/README.md\n"+dependent+"\n"+driftSource {
		t.Errorf("the commit of the verdict has %q", got)
	}
}
