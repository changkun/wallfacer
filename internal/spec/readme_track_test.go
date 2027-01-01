// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
)

// headings returns the headings of the sections of a text.
func headings(text string) (all []string) {
	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "## ") {
			all = append(all, strings.TrimSpace(line))
		}
	}
	return all
}

// A project calls the sections of its specs what it likes. This one has "Git Workflow" for
// the directory intent.
func TestAddToRoadmap_FindsTheSectionByItsSpecs(t *testing.T) {
	root := filepath.Join(repoRootDir(t), "specs")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	var tracks []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			tracks = append(tracks, e.Name())
		}
	}
	if len(tracks) == 0 {
		t.Fatal("no directory under specs/")
	}

	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "specs", "README.md"), readme, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, track := range tracks {
		if err := AddToRoadmap(In(computer.New(), ws, Usual), Meta{Path: "specs/" + track + "/new.md", Status: StatusVague, Summary: "New"}); err != nil {
			t.Fatal(err)
		}
	}
	got := readReadme(t, ws)
	if before, after := headings(string(readme)), headings(got); strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Errorf("the sections are\n%s\nwant those that were there\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
	}
	for _, track := range tracks {
		if row := "| [new.md](" + track + "/new.md) | Vague | New |"; strings.Count(got, row) != 1 {
			t.Errorf("the new spec of %s is there %d times", track, strings.Count(got, row))
		}
	}
}

// A link in the last column, or in the prose of another section, makes no section of a track.
func TestAddToRoadmap_LooksAtTheSpecsOfTheTableOnly(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, "specs"), 0o755); err != nil {
		t.Fatal(err)
	}
	const before = "# Specs\n\n## Payments\n\nSee [the shop](web/shop.md).\n\n| Spec | Status | Delivers |\n|---|---|---|\n" +
		"| [card.md](payments/card.md) | Vague | Cards, after [the shop](web/shop.md) |\n\n" +
		"## The shop\n\n| Spec | Status | Delivers |\n|---|---|---|\n| [shop.md](./web/shop.md) | Vague | The shop |\n"
	if err := os.WriteFile(filepath.Join(ws, "specs", "README.md"), []byte(before), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := AddToRoadmap(In(computer.New(), ws, Usual), Meta{Path: "specs/web/cart.md", Status: StatusVague, Summary: "The cart"}); err != nil {
		t.Fatal(err)
	}
	if got, want := readReadme(t, ws), before+"| [cart.md](web/cart.md) | Vague | The cart |\n"; got != want {
		t.Errorf("the file is\n%s\nwant\n%s", got, want)
	}
}
