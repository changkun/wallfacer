// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec_test

import (
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// TestArchive_WhereTheSpecsAreElsewhere archives a spec that the person keeps in docs/plans, in a
// repository whose folder specs/ is something else, such as that of a test framework.
func TestArchive_WhereTheSpecsAreElsewhere(t *testing.T) {
	t.Parallel()
	repo := spectest.Repo(t)
	texts := map[string]string{
		"README.md":             "[a](docs/plans/local/a.md), [test](specs/local/a.md)\n",
		"docs/guide.md":         "[a](plans/local/a.md), [test](../specs/local/a.md)\n",
		"specs/local/a.md":      "Of the tests. [a](../../docs/plans/local/a.md)\n",
		"docs/plans/README.md":  "[a](local/a.md), [guide](../guide.md)\n",
		"docs/plans/local/a.md": spectest.Validated + "\n[guide](../../guide.md)\n",
	}
	for file, text := range texts {
		spectest.Write(t, repo, file, text)
	}
	testrepo.Git(t, repo, "add", "-A")
	testrepo.Git(t, repo, "commit", "-qm", "seed")

	f, found := spec.Find([]spec.Place{spectest.At(repo, "docs/plans")}, "specs/local/a.md")
	if !found {
		t.Fatal("the spec is not found")
	}
	if err := f.Archive(t.Context(), func(string, *spec.Spec) error { return nil }); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{
		"README.md":            "[a](docs/plans/.archive/local/a.md), [test](specs/local/a.md)\n",
		"docs/guide.md":        "[a](plans/.archive/local/a.md), [test](../specs/local/a.md)\n",
		"specs/local/a.md":     "Of the tests. [a](../../docs/plans/.archive/local/a.md)\n",
		"docs/plans/README.md": "[a](.archive/local/a.md), [guide](../guide.md)\n",
	} {
		if got := spectest.Read(t, repo, file); got != want {
			t.Errorf("%s is %q, want %q", file, got, want)
		}
	}
	if got := testrepo.Git(t, repo, "status", "--porcelain"); got != "" {
		t.Errorf("not committed: %s", got)
	}

	f, _ = spec.Find([]spec.Place{spectest.At(repo, "docs/plans")}, "specs/local/a.md")
	if err := f.Unarchive(t.Context()); err != nil {
		t.Fatal(err)
	}
	for file, want := range texts {
		if got := spectest.Read(t, repo, file); got != want {
			t.Errorf("back, %s is %q, want %q", file, got, want)
		}
	}
}

// A spec is found again in the history whatever its name has, and whatever a person has set for
// the searches of their own.
func TestUnarchive_FindsWhatWasArchived(t *testing.T) {
	t.Parallel()
	repo := spectest.Repo(t)
	const address = "specs/local/a+b (1).md"
	const below = "specs/local/a+b (1)/c.md"
	spectest.Write(t, repo, address, spectest.Validated)
	spectest.Write(t, repo, below, spectest.Validated)
	testrepo.Git(t, repo, "add", "-A")
	testrepo.Git(t, repo, "commit", "-qm", "seed")
	testrepo.Git(t, repo, "config", "grep.patternType", "fixed")
	find := func() spec.File {
		f, found := spec.Find(spectest.In(repo), address)
		if !found {
			t.Fatal("the spec is not found")
		}
		return f
	}
	if err := find().Archive(t.Context(), func(string, *spec.Spec) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := find().Unarchive(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{address, below} {
		if got := spectest.Read(t, repo, file); got != spectest.Validated {
			t.Errorf("%s is back as\n%s", file, got)
		}
	}
}
