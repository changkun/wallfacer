// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/testenv"
)

// commitSpecTexts writes files into the repository of the fixture and commits them.
func (f *dispatchFixture) commitSpecTexts(t *testing.T, texts map[string]string) {
	t.Helper()
	for path, text := range texts {
		writeTestSpec(t, f.ws, path, text)
		runGit(t, f.ws, "add", path)
	}
	runGit(t, f.ws, "commit", "-qm", "texts", "--", ".", ":!notes.txt")
}

// wantTexts checks the end of each file, which is all of it but the header of a spec.
func (f *dispatchFixture) wantTexts(t *testing.T, when string, texts map[string]string) {
	t.Helper()
	for path, want := range texts {
		if got := readTestFile(t, f.ws, path); !strings.HasSuffix(got, want) {
			t.Errorf("%s, %s = %q, want it to end in %q", when, path, got, want)
		}
	}
}

// TestSpecArchive_LinksFollow archives a spec with one below it and brings it back. The links to
// both and the links in them lead to the same files all the time, and each step is one commit.
func TestSpecArchive_LinksFollow(t *testing.T) {
	t.Parallel()
	const path, below, other = "specs/local/p.md", "specs/local/p/below.md", "specs/cloud/other.md"
	f := newSpecRepo(t)
	complete := specInStatus(spec.StatusComplete)
	texts := map[string]string{
		"docs/guide.md":            "# Guide\n",
		"specs/local/my plan.md":   complete,
		"specs/local/untouched.md": complete + "\n[other](../cloud/other.md) and `[p](p.md)`\n",
		"specs/README.md": "| Spec | Delivers |\n|---|---|\n| [p.md](local/p.md) | See [below](local/p/below.md#goal). |\n\n" +
			"[The plan](<local/p.md> \"Its (old) plan\"), [the same][p] and [other](cloud/other.md).\n\n" +
			"```md\n[p.md](local/p.md)\n```\n\n[p]: local/p.md\n",
		other: strings.Replace(complete, "depends_on: []", "depends_on:\n  - "+path, 1) +
			"\n[p](../local/p.md#goal), [below](../local/p/below.md), [web](https://example.com/local/p.md), `[p](../local/p.md)`\n",
		path: complete + "\n[below](p/below.md), [other](../cloud/other.md?plain=1#goal), [plan](my%20plan.md), [docs](../../docs/guide.md), " +
			"[folder](../cloud/), [gone](../cloud/gone.md), [here](#goal), [web](https://example.com/), [sibling](../../../lib/a.md)\n",
		below: complete + "\r\n[up](../p.md), [other](../../cloud/other.md)\r\n",
	}
	f.commitSpecTexts(t, texts)

	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, `"status":"archived"`)
	f.wantCommit(t, path+": archive (1 + 1 descendants)",
		spec.ArchivePath(path), spec.ArchivePath(below), "specs/README.md", other, path, below)
	f.wantTexts(t, "archived", map[string]string{
		"specs/README.md": "| Spec | Delivers |\n|---|---|\n| [p.md](.archive/local/p.md) | See [below](.archive/local/p/below.md#goal). |\n\n" +
			"[The plan](<.archive/local/p.md> \"Its (old) plan\"), [the same][p] and [other](cloud/other.md).\n\n" +
			"```md\n[p.md](local/p.md)\n```\n\n[p]: .archive/local/p.md\n",
		other: "\n[p](../.archive/local/p.md#goal), [below](../.archive/local/p/below.md), [web](https://example.com/local/p.md), `[p](../local/p.md)`\n",
		spec.ArchivePath(path): "\n[below](p/below.md), [other](../../cloud/other.md?plain=1#goal), [plan](../../local/my%20plan.md), [docs](../../../docs/guide.md), " +
			"[folder](../../cloud/), [gone](../cloud/gone.md), [here](#goal), [web](https://example.com/), [sibling](../../../../lib/a.md)\n",
		spec.ArchivePath(below): "[up](../p.md), [other](../../../cloud/other.md)\n",
	})
	if got := readSpec(t, f.ws, other).DependsOn; len(got) != 1 || got[0] != path {
		t.Errorf("depends_on = %v, want the path that the spec is known by", got)
	}

	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, `"status":"complete"`)
	f.wantCommit(t, path+": unarchive",
		spec.ArchivePath(path), spec.ArchivePath(below), "specs/README.md", other, path, below)
	texts[below] = strings.ReplaceAll(texts[below], "\r\n", "\n") // as every change of a header does
	f.wantTexts(t, "back", texts)
}

// TestSpecArchive_LinksFromTheRepository archives a spec that is linked from other texts of the
// repository, and brings it back. The links follow in the same commit, which has nothing else that the
// user has written there. A text that git does not know follows and stays uncommitted, and one that
// git ignores is not touched.
func TestSpecArchive_LinksFromTheRepository(t *testing.T) {
	t.Parallel()
	const path, spaced = "specs/local/p.md", "docs/a guide/Notes.MD"
	f := newSpecRepo(t)
	texts := map[string]string{
		".gitignore": "/packages/\n",
		"AGENTS.md":  "How: [the plan](specs/local/p.md#goal), `[p](specs/local/p.md)`.\n\nSecond.\n",
		spaced:       "[p]: <../../specs/local/p.md> \"The plan\"\n",
		"README.md":  "[docs](docs/) and [AGENTS](AGENTS.md)\n",
		path:         specInStatus(spec.StatusValidated) + "\n[agents](../../AGENTS.md)\n",
	}
	f.commitSpecTexts(t, texts)
	texts["AGENTS.md"] = strings.Replace(texts["AGENTS.md"], "Second.", editOfUser, 1)
	texts["draft.md"] = "[p](specs/local/p.md)\n"
	texts["packages/a/README.md"] = "[p](../../specs/local/p.md)\n"
	for _, file := range []string{"AGENTS.md", "draft.md", "packages/a/README.md"} {
		writeTestSpec(t, f.ws, file, texts[file])
	}
	const left = "M AGENTS.md\nA  notes.txt\n?? draft.md"

	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, "")
	if got, want := gitOutput(t, f.ws, "log", "-1", "--format=%s", "--name-only", "--no-renames", "-z"),
		path+": archive\x00\n"+strings.Join([]string{"AGENTS.md", spaced, spec.ArchivePath(path), path}, "\x00")+"\x00"; got != want {
		t.Errorf("last commit = %q, want %q", got, want)
	}
	if got := gitOutput(t, f.ws, "status", "--porcelain"); got != left {
		t.Errorf("status = %q, want what the user has written", got)
	}
	f.wantTexts(t, "archived", map[string]string{
		"AGENTS.md":            "How: [the plan](specs/.archive/local/p.md#goal), `[p](specs/local/p.md)`.\n\n" + editOfUser + "\n",
		spaced:                 "[p]: <../../specs/.archive/local/p.md> \"The plan\"\n",
		"README.md":            texts["README.md"],
		"draft.md":             "[p](specs/.archive/local/p.md)\n",
		"packages/a/README.md": texts["packages/a/README.md"],
		spec.ArchivePath(path): "\n[agents](../../../AGENTS.md)\n",
	})

	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, `"status":"validated"`)
	f.wantTexts(t, "back", texts)
	if got := gitOutput(t, f.ws, "status", "--porcelain"); got != left {
		t.Errorf("status = %q, want what the user has written", got)
	}
	if got := gitOutput(t, f.ws, "diff", "--stat", "HEAD~2", "HEAD"); got != "" {
		t.Errorf("the two commits leave a difference: %s", got)
	}
}

// TestSpecArchive_LinksOfNeighbors archives specs that link to each other and stand in rows next
// to each other, and brings them back in the same order.
func TestSpecArchive_LinksOfNeighbors(t *testing.T) {
	t.Parallel()
	const a, b = "specs/local/a.md", "specs/cloud/b.md"
	f := newSpecRepo(t)
	texts := map[string]string{
		"specs/README.md": "| [a](local/a.md) |\n| [b](cloud/b.md) |\n",
		a:                 specInStatus(spec.StatusComplete) + "\n[b](../cloud/b.md)\n",
		b:                 specInStatus(spec.StatusStale) + "\n[a](../local/a.md)\n",
	}
	f.commitSpecTexts(t, texts)

	for _, path := range []string{a, b} {
		wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, "")
	}
	f.wantTexts(t, "archived", map[string]string{
		"specs/README.md":   "| [a](.archive/local/a.md) |\n| [b](.archive/cloud/b.md) |\n",
		spec.ArchivePath(a): "\n[b](../cloud/b.md)\n",
		spec.ArchivePath(b): "\n[a](../local/a.md)\n",
	})
	// Written while both were in the archive.
	writeTestSpec(t, f.ws, "specs/new.md", "[a](.archive/local/a.md)\n")

	wantResponse(t, transitionSpec(t, f.h, "unarchive", a), http.StatusOK, `"status":"complete"`)
	f.wantTexts(t, "one back", map[string]string{
		"specs/README.md":   "| [a](local/a.md) |\n| [b](.archive/cloud/b.md) |\n",
		"specs/new.md":      "[a](local/a.md)\n",
		a:                   "\n[b](../.archive/cloud/b.md)\n",
		spec.ArchivePath(b): "\n[a](../../local/a.md)\n",
	})
	wantResponse(t, transitionSpec(t, f.h, "unarchive", b), http.StatusOK, `"status":"stale"`)
	f.wantTexts(t, "both back", texts)
}

// TestSpecArchive_LinksFromBefore brings a spec back that was archived when links did not
// follow. Its links are right again without a change.
func TestSpecArchive_LinksFromBefore(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newSpecRepo(t)
	const link = "\n[b](../cloud/b.md)\n"
	f.commitSpecTexts(t, map[string]string{
		"specs/README.md":      "[a](local/a.md)\n",
		"specs/cloud/b.md":     specInStatus(spec.StatusDrafted),
		spec.ArchivePath(path): specInStatus(spec.StatusArchived) + link,
	})
	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, `"status":"drafted"`)
	f.wantTexts(t, "back", map[string]string{"specs/README.md": "[a](local/a.md)\n", path: link})
}

// TestSpecArchive_AllOrNothing leaves every file as it was when the links of one cannot be written.
func TestSpecArchive_AllOrNothing(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	h, ws := newTestHandlerWithWorkspaces(t)
	texts := map[string]string{
		path:               specInStatus(spec.StatusComplete) + "\n[b](../cloud/b.md)\n",
		"specs/cloud/b.md": specInStatus(spec.StatusDrafted) + "\n[a](../local/a.md)\n",
	}
	for path, text := range texts {
		writeTestSpec(t, ws, path, text)
	}
	writeTestSpec(t, ws, "specs/zz/c.md", "[a](../local/a.md)\n") // the last one to be written
	testenv.MakeReadOnly(t, filepath.Join(ws, "specs", "zz"))

	wantResponse(t, transitionSpec(t, h, "archive", path), http.StatusInternalServerError, "spec_not_saved")
	for path, text := range texts {
		if got := readTestFile(t, ws, path); got != text {
			t.Errorf("%s = %q, want it as it was", path, got)
		}
	}
	if _, err := os.Stat(filepath.Join(ws, "specs", ".archive")); err == nil {
		t.Error("something is in the archive")
	}
}

// TestSpecArchive_RowsFollow archives specs and brings them back. The rows of the roadmap that
// say the status of one say the new one, and no other cell changes.
func TestSpecArchive_RowsFollow(t *testing.T) {
	t.Parallel()
	const path, below, noted = "specs/local/p.md", "specs/local/p/below.md", "specs/local/noted.md"
	f := newSpecRepo(t)
	roadmap := func(dir, p, below string) string {
		return "| Status | Means |\n|---|---|\n| Drafted | [p](" + dir + "local/p.md) was one |\n\n" +
			"| Spec | Status | Delivers |\n|---|---|---|\n" +
			"| [p.md](" + dir + "local/p.md) | " + p + " | Drafted, after [other](cloud/other.md) |\n" +
			"| [below.md](" + dir + "local/p/below.md) | " + below + " | |\n" +
			"| [other.md](cloud/other.md) | Drafted | for [p](" + dir + "local/p.md) |\n" +
			"| [noted.md](local/noted.md) | Drafted in part | |\n"
	}
	f.commitSpecTexts(t, map[string]string{
		"specs/README.md":      roadmap("", "Drafted", "**Complete**"),
		path:                   specInStatus(spec.StatusDrafted),
		below:                  specInStatus(spec.StatusComplete),
		noted:                  specInStatus(spec.StatusDrafted),
		"specs/cloud/other.md": specInStatus(spec.StatusDrafted),
	})

	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, "")
	f.wantTexts(t, "archived", map[string]string{"specs/README.md": roadmap(".archive/", "**Archived**", "**Archived**")})
	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, "")
	f.wantTexts(t, "back", map[string]string{"specs/README.md": roadmap("", "Drafted", "**Complete**")})

	wantResponse(t, transitionSpec(t, f.h, "archive", noted), http.StatusOK, "")
	want := strings.Replace(roadmap("", "Drafted", "**Complete**"), "(local/noted.md)", "(.archive/local/noted.md)", 1)
	f.wantTexts(t, "with a note", map[string]string{"specs/README.md": want})
}

// TestSpecArchive_AtOnce archives specs at the same time. Each commit has the row of its own spec
// and of no other.
func TestSpecArchive_AtOnce(t *testing.T) {
	t.Parallel()
	const many = 8
	f := newSpecRepo(t)
	texts := map[string]string{}
	for i := range many {
		texts[fmt.Sprintf("specs/local/%d.md", i)] = specInStatus(spec.StatusComplete)
		texts["specs/README.md"] += fmt.Sprintf("| [%d](local/%d.md) |\n", i, i)
	}
	f.commitSpecTexts(t, texts)

	var all sync.WaitGroup
	for i := range many {
		all.Go(func() {
			if w := transitionSpec(t, f.h, "archive", fmt.Sprintf("specs/local/%d.md", i)); w.Code != http.StatusOK {
				t.Errorf("archive %d: %d %s", i, w.Code, w.Body)
			}
		})
	}
	all.Wait()
	for i := range many {
		path := fmt.Sprintf("specs/local/%d.md", i)
		changed := gitOutput(t, f.ws, "log", "--format=", "--unified=0", "--patch", "--grep", path+": archive", "--", "specs/README.md")
		if added := strings.Count(changed, "\n+|"); added != 1 || !strings.Contains(changed, fmt.Sprintf("+| [%d](.archive/local/%d.md) |", i, i)) {
			t.Errorf("the commit of %s changes the roadmap by\n%s\nwant its own row", path, changed)
		}
	}
	if got := gitOutput(t, f.ws, "status", "--porcelain"); got != "A  notes.txt" {
		t.Errorf("status = %q, want only the user's staged file", got)
	}
}
