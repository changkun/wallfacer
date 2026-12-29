// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"net/http"
	"strings"
	"testing"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// The words that the user has put into files and not committed. One is staged.
const editOfUser, stagedByUser = "Edited by the user.", "Staged by the user."

// editByUser commits a spec, one that links to it and a roadmap, and then puts a line into each
// that is staged and one that is not.
func (f *dispatchFixture) editByUser(t *testing.T, path, text, linking string) {
	t.Helper()
	const lines = "\nFirst.\n\nSecond.\n"
	f.commitSpecTexts(t, map[string]string{
		path:              text + lines,
		linking:           specInStatus(spec.StatusDrafted) + "\n[a](../" + strings.TrimPrefix(path, "specs/") + ")\n" + lines,
		"specs/README.md": roadmapOf(path, "Drafted", linking, "Drafted") + lines,
	})
	for _, file := range []string{path, linking, "specs/README.md"} {
		text := strings.Replace(readTestFile(t, f.ws, file), "First.", stagedByUser, 1)
		writeTestSpec(t, f.ws, file, text)
		runGit(t, f.ws, "add", file)
		writeTestSpec(t, f.ws, file, strings.Replace(text, "Second.", editOfUser, 1))
	}
}

// wantEditsLeft checks that each file has the words of the user in the folder, that one of them is
// staged, and that the last commit has neither. All three have the text that is wanted.
func (f *dispatchFixture) wantEditsLeft(t *testing.T, when string, files map[string]string) {
	t.Helper()
	for file, want := range files {
		for version, has := range map[string]struct {
			text           string
			staged, edited bool
		}{
			"in the folder": {readTestFile(t, f.ws, file), true, true},
			"staged":        {gitOutput(t, f.ws, "show", ":"+file), true, false},
			"committed":     {gitOutput(t, f.ws, "show", "HEAD:"+file), false, false},
		} {
			if !strings.Contains(has.text, want) {
				t.Errorf("%s, %s %s has no %q:\n%s", when, file, version, want, has.text)
			}
			if strings.Contains(has.text, stagedByUser) != has.staged || strings.Contains(has.text, editOfUser) != has.edited {
				t.Errorf("%s, %s %s has not the right words of the user:\n%s", when, file, version, has.text)
			}
		}
	}
}

// TestSpecEdits_StayWithTheUser presses each button of a spec while the user works on it and on the
// roadmap. The commit has what the button did and nothing of the user.
func TestSpecEdits_StayWithTheUser(t *testing.T) {
	t.Parallel()
	const path, linking = "specs/local/a.md", "specs/cloud/b.md"
	for _, tc := range simpleActions {
		t.Run(tc.action, func(t *testing.T) {
			t.Parallel()
			f := newSpecRepo(t)
			f.editByUser(t, path, specInStatus(tc.from), linking)
			wantResponse(t, transitionSpec(t, f.h, tc.action, path), http.StatusOK, "")
			want := map[string]string{path: "\nstatus: " + string(tc.to) + "\n"}
			changed := []string{path}
			if tc.from != tc.to {
				cell := map[spec.Status]string{
					spec.StatusValidated: "Validated", spec.StatusStale: "Stale", spec.StatusDrafted: "Drafted", spec.StatusComplete: "**Complete**",
				}[tc.to]
				want["specs/README.md"] = "(local/a.md) | " + cell + " |"
				if cell != "Drafted" {
					changed = []string{"specs/README.md", path}
				}
			}
			f.wantEditsLeft(t, "after "+tc.action, want)
			if got := gitOutput(t, f.ws, "show", "--name-only", "--format=", "HEAD"); got != strings.Join(changed, "\n") {
				t.Errorf("the commit has %q, want %v", got, changed)
			}
		})
	}
}

// TestSpecEdits_StayThroughTheArchive archives a spec and brings it back while the user works on it,
// on a spec that links to it and on the roadmap.
func TestSpecEdits_StayThroughTheArchive(t *testing.T) {
	t.Parallel()
	const path, linking = "specs/local/a.md", "specs/cloud/b.md"
	f := newSpecRepo(t)
	f.commitSpecTexts(t, map[string]string{"specs/local/a.txt": "[a](a.md), in a text without links\n"})
	f.editByUser(t, path, specInStatus(spec.StatusDrafted), linking)

	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, "")
	f.wantEditsLeft(t, "archived", map[string]string{
		spec.ArchivePath(path): "\nstatus: archived\n",
		linking:                "[a](../.archive/local/a.md)",
		"specs/README.md":      "(.archive/local/a.md) | **Archived** |",
	})
	want := "MM specs/.archive/local/a.md\nMM specs/README.md\nMM " + linking
	if got := gitOutput(t, f.ws, "status", "--porcelain", "--", "specs"); got != want {
		t.Errorf("status = %q, want the edits of the user alone", got)
	}

	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, `"status":"drafted"`)
	f.wantEditsLeft(t, "back", map[string]string{
		path:              "\nstatus: drafted\n",
		linking:           "[a](../local/a.md)",
		"specs/README.md": "(local/a.md) | Drafted |",
	})
	if got := gitOutput(t, f.ws, "diff", "--stat", "HEAD~2", "HEAD"); got != "" {
		t.Errorf("the two commits leave a difference: %s", got)
	}
}

// TestSpecEdits_StayOnTheBoard sends a spec to the board and lets its task land while the user works
// on it.
func TestSpecEdits_StayOnTheBoard(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newSpecRepo(t)
	f.editByUser(t, path, testSpecValidated, "specs/cloud/b.md")

	task := f.dispatch(t, false, path).Dispatched[0].TaskID
	f.wantEditsLeft(t, "dispatched", map[string]string{path: "\ndispatched_task_id: " + task + "\n"})
	SpecCompletionHook(func() []spec.Place { return spectest.In(f.ws) }, nil)(f.tasks(t)[0])
	f.wantEditsLeft(t, "landed", map[string]string{path: "\nstatus: complete\n", "specs/README.md": "(local/a.md) | **Complete** |"})
}

// TestSpecEdits_HeaderNotCommitted presses a button on a document that the user has made a spec by
// hand. Without a header in the last commit there is nothing to commit the status to.
func TestSpecEdits_HeaderNotCommitted(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newSpecRepo(t)
	f.commitSpecTexts(t, map[string]string{path: "# A document\n", "specs/README.md": roadmapOf(path, "Drafted")})
	writeTestSpec(t, f.ws, path, specInStatus(spec.StatusDrafted))

	wantResponse(t, transitionSpec(t, f.h, "validate", path), http.StatusOK, "")
	f.wantRoadmap(t, "validated", path, "Validated")
	if got := readStatus(t, f.ws, path); got != spec.StatusValidated {
		t.Errorf("status = %q, want validated", got)
	}
	if got := lastCommitSubject(t, f.ws); got != "texts" {
		t.Errorf("last commit = %q, want none", got)
	}
	if got := gitOutput(t, f.ws, "status", "--porcelain", "--", "specs"); got != "M specs/README.md\n M "+path {
		t.Errorf("status = %q, want both files changed in the folder alone", got)
	}
}

// TestSpecEdits_InTheSameLine presses a button on a spec whose status and row the user has changed
// by hand. The commit takes the spec from the status that is committed to the new one.
func TestSpecEdits_InTheSameLine(t *testing.T) {
	t.Parallel()
	const path = "specs/local/a.md"
	f := newSpecRepo(t)
	f.commitSpecTexts(t, map[string]string{path: specInStatus(spec.StatusDrafted), "specs/README.md": roadmapOf(path, "Drafted")})
	writeTestSpec(t, f.ws, path, specInStatus(spec.StatusComplete))
	mine := strings.Replace(roadmapOf(path, "**Complete**"), "| Drafted |", "| "+editOfUser+" |", 1)
	writeTestSpec(t, f.ws, "specs/README.md", mine)

	wantResponse(t, transitionSpec(t, f.h, "stale", path), http.StatusOK, "")
	if got, want := readTestFile(t, f.ws, "specs/README.md"), strings.Replace(mine, "**Complete**", "Stale", 1); got != want {
		t.Errorf("the roadmap is\n%s\nwant\n%s", got, want)
	}
	if got, want := gitOutput(t, f.ws, "show", "HEAD:specs/README.md")+"\n", roadmapOf(path, "Stale"); got != want {
		t.Errorf("the committed roadmap is\n%s\nwant\n%s", got, want)
	}
	if got := gitOutput(t, f.ws, "status", "--porcelain", "--", "specs"); got != "M specs/README.md" {
		t.Errorf("status = %q, want only the edit of the row", got)
	}
}

// TestSpecEdits_NewSpec presses buttons on a spec that the user has not committed. It stays so, and the commit has the links to it that are committed.
func TestSpecEdits_NewSpec(t *testing.T) {
	t.Parallel()
	const path, linking = "specs/local/new.md", "specs/cloud/b.md"
	f := newSpecRepo(t)
	f.commitSpecTexts(t, map[string]string{linking: specInStatus(spec.StatusDrafted) + "\n[new](../local/new.md)\n"})
	writeTestSpec(t, f.ws, path, specInStatus(spec.StatusDrafted))

	wantResponse(t, transitionSpec(t, f.h, "stale", path), http.StatusOK, "")
	if got := lastCommitSubject(t, f.ws); got != "texts" {
		t.Errorf("last commit = %q, want none for a spec that is in no commit", got)
	}
	wantResponse(t, transitionSpec(t, f.h, "archive", path), http.StatusOK, "")
	if got := gitOutput(t, f.ws, "show", "--name-only", "--format=%s", "HEAD"); got != path+": archive\n\n"+linking {
		t.Errorf("last commit = %q, want the link alone", got)
	}
	if got := gitOutput(t, f.ws, "status", "--porcelain", "--untracked-files=all", "--", "specs"); got != "?? "+spec.ArchivePath(path) {
		t.Errorf("status = %q, want the spec of the user", got)
	}
	wantResponse(t, transitionSpec(t, f.h, "unarchive", path), http.StatusOK, `"status":"drafted"`)
}

// TestSpecEdits_AreNotPushed archives a spec where the work is pushed. What the user has written in
// the roadmap does not reach the remote and is still uncommitted.
func TestSpecEdits_AreNotPushed(t *testing.T) {
	t.Parallel()
	const path, linking = "specs/local/a.md", "specs/cloud/b.md"
	f := newSpecRepo(t)
	f.editByUser(t, path, specInStatus(spec.StatusDrafted), linking)
	origin := onGitHub(t, f.ws)
	landsBy(t, f.h, shipchoice.LandPush)

	for _, action := range []string{"stale", "archive"} {
		wantResponse(t, transitionSpec(t, f.h, action, path), http.StatusOK, "")
	}
	waittest.For(t, testwait.Limit, func() bool { return len(f.h.PendingBackground()) == 0 })
	if got, want := gitOutput(t, origin, "rev-parse", "main"), gitOutput(t, f.ws, "rev-parse", "HEAD"); got != want {
		t.Fatalf("the remote is at %s, want %s", got, want)
	}
	pushed := gitOutput(t, origin, "log", "--patch", "main")
	if !strings.Contains(pushed, "+| [local/a.md](.archive/local/a.md) | **Archived** |") {
		t.Errorf("the pushed commits do not have the row:\n%s", pushed)
	}
	if strings.Contains(pushed, editOfUser) || strings.Contains(pushed, stagedByUser) {
		t.Errorf("the pushed commits have the words of the user:\n%s", pushed)
	}
	f.wantEditsLeft(t, "after the push", map[string]string{"specs/README.md": "**Archived**"})
}
