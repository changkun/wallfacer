// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

func TestSnapshot_TellsWhatWasWrittenAfterIt(t *testing.T) {
	t.Parallel()
	repo := spectest.Repo(t)
	spectest.Write(t, repo, "specs/a.md", "edited before\n")
	spectest.Write(t, repo, "specs/b.md", "created before\n")
	spectest.Write(t, repo, "specs/c.md", "created before\n")
	before, err := spectest.At(repo, spec.Usual).Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	spectest.Write(t, repo, "specs/c.md", "and written again\n")
	spectest.Write(t, repo, "specs/d.md", "created after\n")
	spectest.Write(t, repo, "other.md", "outside\n")
	if written, err := before.Written(t.Context()); err != nil || !slices.Equal(written, []string{"specs/c.md", "specs/d.md"}) {
		t.Errorf("written: %q, %v", written, err)
	}

	testrepo.Git(t, repo, "add", "-A")
	testrepo.Git(t, repo, "commit", "-qm", "all")
	clean, err := spectest.At(repo, spec.Usual).Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(repo, "specs", "a.md")); err != nil {
		t.Fatal(err)
	}
	if written, err := clean.Written(t.Context()); err != nil || !slices.Equal(written, []string{"specs/a.md"}) {
		t.Errorf("deleted: %q, %v", written, err)
	}

	outside, err := spectest.At(t.TempDir(), spec.Usual).Snapshot(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if written, err := outside.Written(t.Context()); err != nil || len(written) > 0 {
		t.Errorf("outside a repository: %q, %v", written, err)
	}
}

// asked is a tester that keeps what it was asked.
type asked struct{ spec.DriftTestInput }

func (a *asked) AssessDrift(_ context.Context, in spec.DriftTestInput) (spec.DriftVerdict, error) {
	a.DriftTestInput = in
	return spec.DriftVerdict{}, nil
}

// Who judges a change is told when it is longer than what they are shown.
func TestAssess_ShowsTheChange(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{"short": "short\n", "long": strings.Repeat("a line of a long file\n", 200_000)} {
		repo := spectest.Repo(t)
		spectest.Write(t, repo, "specs/local/a.md", spectest.Validated)
		testrepo.Git(t, repo, "add", "-A")
		testrepo.Git(t, repo, "commit", "-qm", "the spec")
		base := testrepo.Git(t, repo, "rev-parse", "HEAD")
		spectest.Write(t, repo, "internal/a.txt", text)
		spectest.Write(t, repo, "internal/b.txt", "short\n")
		testrepo.Git(t, repo, "add", "-A")
		testrepo.Git(t, repo, "commit", "-qm", "the work")

		f, _ := spec.Find(spectest.In(repo), "specs/local/a.md")
		var got asked
		if err := f.Assess(t.Context(), &got, uuid.New(), base, testrepo.Git(t, repo, "rev-parse", "HEAD")); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got.ChangedFiles, []string{"internal/a.txt", "internal/b.txt"}) {
			t.Errorf("%s: changed are %q", name, got.ChangedFiles)
		}
		if told := strings.Contains(got.Diff, "The change is longer"); !strings.Contains(got.Diff, "+++ b/internal/a.txt") || told != (name == "long") {
			t.Errorf("%s: %d bytes, told: %v", name, len(got.Diff), told)
		}
	}
}
