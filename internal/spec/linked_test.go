// SPDX-FileCopyrightText: 2027 Changkun Ou
// SPDX-License-Identifier: MIT

package spec_test

import (
	"os"
	"path/filepath"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// linked makes a link, where the system has any.
func linked(t *testing.T, to, at string) {
	t.Helper()
	if err := os.Symlink(to, at); err != nil {
		t.Skipf("no links here: %v", err)
	}
}

func TestPlace_CountBehindALink(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	spectest.Write(t, folder, "docs/plans/local/a.md", spectest.Validated)
	linked(t, filepath.Join("docs", "plans"), filepath.Join(folder, "specs"))
	place := spectest.At(folder, spec.Usual)
	if got := place.Count(); got != 1 || !place.HasFiles() {
		t.Errorf("%d specs are counted in a folder that is a link", got)
	}
}

// TestArchive_TrackThatIsALink archives a spec in a track that is a link, and the specs beside it stay
// where they are.
func TestArchive_TrackThatIsALink(t *testing.T) {
	t.Parallel()
	repo := spectest.Repo(t)
	for _, name := range []string{"a", "b"} {
		spectest.Write(t, repo, "docs/plans/"+name+".md", spectest.Validated)
	}
	spectest.Write(t, repo, "specs/README.md", "# Specs\n")
	linked(t, filepath.Join("..", "docs", "plans"), filepath.Join(repo, "specs", "local"))
	testrepo.Git(t, repo, "add", "-A")
	testrepo.Git(t, repo, "commit", "-qm", "seed")

	f, found := spec.Find(spectest.In(repo), "specs/local/a.md")
	if !found {
		t.Fatal("the spec is not found")
	}
	if err := f.Archive(t.Context(), func(string, *spec.Spec) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if got := spectest.Read(t, repo, "specs/local/b.md"); got != spectest.Validated {
		t.Errorf("the spec beside it is %q", got)
	}
}
