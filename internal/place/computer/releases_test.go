// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package computer_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// subjectsOf returns what some commits are about, in their order.
func subjectsOf(commits []place.InRange) string {
	var subjects []string
	for _, c := range commits {
		subjects = append(subjects, c.Subject)
	}
	return strings.Join(subjects, ", ")
}

func TestRepository_Tags(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	if tags, err := repo.Tags(t.Context(), ""); err != nil || len(tags) != 0 {
		t.Errorf("before the first one there are %+v (%v)", tags, err)
	}
	first := testrepo.Tip(t, folder, "HEAD")
	git(t, folder, "tag", "v1")
	git(t, folder, "switch", "-q", "-c", "side")
	commit(t, folder, "aside.txt", "aside\n")
	git(t, folder, "tag", "-a", "-m", "with a text", "v2")
	git(t, folder, "tag", "-a", "-m", "on a tag", "v3", "v2")
	aside := testrepo.Tip(t, folder, "HEAD")

	for in, want := range map[string]map[string]string{
		"":     {"v1": first, "v2": aside, "v3": aside},
		"main": {"v1": first},
		first:  {"v1": first},
	} {
		tags, err := repo.Tags(t.Context(), in)
		must(t, err)
		got := map[string]string{}
		for _, tag := range tags {
			got[tag.Name] = tag.Commit
			if tag.At.IsZero() {
				t.Errorf("nobody knows when %s was made", tag.Name)
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("in %q there are the tags %v, want %v", in, got, want)
		}
	}
	if _, err := repo.Tags(t.Context(), "gone"); err == nil || !strings.Contains(err.Error(), "no commit at gone") {
		t.Errorf("a branch that is not there: %v", err)
	}
}

func TestRepository_CommitsIn(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	first := testrepo.Tip(t, folder, "HEAD")
	git(t, folder, "switch", "-q", "-c", "side")
	side := commit(t, folder, "side", "side\n")
	git(t, folder, "switch", "-q", "main")
	commit(t, folder, "one", "one\n")
	git(t, folder, "-c", "user.name=Kim Lee", "-c", "user.email=k@example.com", "merge", "-q", "--no-ff", "-m", "both\n\nThe two lines.", "side")
	for _, c := range []struct {
		of   place.Range
		most int
		want string
	}{
		{place.Range{To: "main"}, 9, "both, side, one, init"},
		{place.Range{To: "main"}, 2, "both, side"},
		{place.Range{To: "main", Without: []string{first}}, 9, "both, side, one"},
		{place.Range{To: "main", Without: []string{first, "side"}}, 9, "both, one"},
		{place.Range{To: first}, 9, "init"},
		{place.Range{To: first, Without: []string{first}}, 9, ""},
	} {
		got, err := repo.CommitsIn(t.Context(), c.of, c.most)
		if err != nil || subjectsOf(got) != c.want {
			t.Errorf("the first %d of %+v are %q (%v), want %q", c.most, c.of, subjectsOf(got), err, c.want)
		}
	}
	both, err := repo.CommitsIn(t.Context(), place.Range{To: "main"}, 1)
	must(t, err)
	if c := both[0]; c.Hash != testrepo.Tip(t, folder, "HEAD") || c.Author != "Kim Lee" || c.Body != "The two lines." || c.At.IsZero() || len(c.Parents) != 2 || c.Parents[1] != side {
		t.Errorf("the merge is %+v", c)
	}

	if n, err := repo.CountIn(t.Context(), place.Range{To: "main", Without: []string{first}}); n != 3 || err != nil {
		t.Errorf("there are %d commits after the first one (%v), want 3", n, err)
	}
	for what, of := range map[string]place.Range{"a commit": {To: strings.Repeat("a", 40)}, "a name": {To: "gone"}, "a name to leave out": {To: "main", Without: []string{"gone"}}} {
		if got, err := repo.CommitsIn(t.Context(), of, 9); err == nil {
			t.Errorf("%s that is not there has the commits %+v", what, got)
		}
		if n, err := repo.CountIn(t.Context(), of); err == nil {
			t.Errorf("%s that is not there has %d commits", what, n)
		}
	}
}

func TestRepository_TagsWith(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	var commits []string
	for i, tag := range []string{"v1", "other", "v2", ""} {
		testrepo.Commit(t, folder, fmt.Sprint(i))
		commits = append(commits, testrepo.Tip(t, folder, "HEAD"))
		if tag != "" {
			git(t, folder, "tag", tag)
		}
	}
	got, err := repo.TagsWith(t.Context(), []string{"v1", "v2"}, commits...)
	if want := map[string]string{commits[0]: "v1", commits[1]: "v2", commits[2]: "v2"}; err != nil || !maps.Equal(got, want) {
		t.Errorf("the tags are %v (%v), want %v", got, err, want)
	}
	if got, err := repo.TagsWith(t.Context(), nil, commits...); len(got) != 0 || err != nil {
		t.Errorf("without a tag they are in %v (%v)", got, err)
	}
}

// The page of the releases asks the same again and again, for hundreds of commits.
func TestRepository_KnowsThePastWithoutAStartOfGit(t *testing.T) {
	folder := testrepo.New(t, "a.txt", "a\n")
	first := testrepo.Tip(t, folder, "HEAD")
	git(t, folder, "tag", "v1")
	testrepo.Commit(t, folder, "two")
	testrepo.Publish(t, folder)
	repo := computer.New().Repository(folder)
	ask := func(t *testing.T) {
		t.Helper()
		ctx := t.Context()
		tips, err := repo.Tips(ctx, repo.Main(ctx))
		must(t, err)
		after := place.Range{To: tips.Here, Without: []string{first}}
		_, err = repo.Tags(ctx, tips.Here)
		must(t, err)
		_, err = repo.CommitsIn(ctx, after, 1)
		must(t, err)
		_, err = repo.CommitsIn(ctx, place.Range{To: tips.Here}, 1)
		must(t, err)
		_, err = repo.CountIn(ctx, after)
		must(t, err)
		_, err = repo.TagsWith(ctx, []string{"v1"}, first)
		must(t, err)
		if !repo.IsIn(ctx, first, tips.Here) || !repo.IsOn(ctx, first, "main") || !repo.IsSent(ctx, first, "main") {
			t.Error("the first commit is not in the history")
		}
	}
	if got := testrepo.Starts(t, ask); len(got) != 6 {
		t.Errorf("the first time git is started for %q, want once for each answer", got)
	}
	if got := testrepo.Starts(t, ask); len(got) != 0 {
		t.Errorf("the second time git is started for %q", got)
	}
}

func TestRepository_IsTagged(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	git(t, folder, "tag", "v1")
	repo := computer.New().Repository(folder)
	for tag, want := range map[string]bool{"v1": true, "v2": false, "main": false} {
		if got, err := repo.IsTagged(t.Context(), tag); got != want || err != nil {
			t.Errorf("there is a tag %s: %t (%v)", tag, got, err)
		}
	}
	for _, tag := range []string{"", "a b", "a..b", "v1.lock"} {
		if got, err := repo.IsTagged(t.Context(), tag); got || !errors.Is(err, place.ErrTagName) {
			t.Errorf("there is a tag %q: %t (%v)", tag, got, err)
		}
	}
	ended, end := context.WithCancel(t.Context())
	end()
	if _, err := repo.IsTagged(ended, "v2"); err == nil || errors.Is(err, place.ErrTagName) {
		t.Errorf("without time to answer the name is wrong: %v", err)
	}
}

func TestRepository_IsAt(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	repo, before := computer.New().Repository(folder), testrepo.Tip(t, folder, "HEAD")
	now := commit(t, folder, "b.txt", "b\n")
	is := func(when, branch, commit string, want bool) {
		t.Helper()
		if got, err := repo.IsAt(t.Context(), branch, commit); got != want || err != nil {
			t.Errorf("%s: %t (%v)", when, got, err)
		}
	}
	is("where it is", "main", now, true)
	is("on another branch", "side", now, false)
	is("at a commit before", "main", before, false)
	write(t, folder, "new.txt", "new\n")
	is("with a file that git does not have", "main", now, true)
	git(t, folder, "tag", "main")
	is("with a tag that is called like the branch", "main", now, true)
	write(t, folder, "a.txt", "changed\n")
	is("with a change", "main", now, false)
	git(t, folder, "checkout", "-q", "--detach", "--force")
	is("without a branch", "main", now, false)

	empty := t.TempDir()
	testrepo.Init(t, empty)
	if got, err := computer.New().Repository(empty).IsAt(t.Context(), "main", now); got || err == nil || !strings.Contains(err.Error(), empty) {
		t.Errorf("without a commit: %t (%v)", got, err)
	}
}

func TestRepository_MakeTag(t *testing.T) {
	t.Parallel()
	folder := testrepo.New(t, "a.txt", "a\n")
	repo, commit := computer.New().Repository(folder), testrepo.Tip(t, folder, "HEAD")
	message := "Two tasks\n\n# not a comment"
	must(t, repo.MakeTag(t.Context(), "v1", commit, message))
	if got := git(t, folder, "tag", "-l", "--format=%(contents)%(*objectname)", "v1"); got != message+"\n"+commit && got != message+commit {
		t.Errorf("the tag says %q", got)
	}
	origin := testrepo.Publish(t, folder)
	must(t, repo.MakeTag(t.Context(), "v2", commit, message))
	if got := git(t, origin, "rev-parse", "v2^{commit}"); got != commit {
		t.Errorf("at the remote the tag is on %s, want %s", got, commit)
	}
	if err := repo.MakeTag(t.Context(), "v2", commit, message); err == nil || !strings.Contains(err.Error(), "make the tag v2") {
		t.Errorf("a tag that is there already: %v", err)
	}

	// Somebody else was faster.
	git(t, folder, "tag", "-d", "v2")
	err := repo.MakeTag(t.Context(), "v2", commit, "another text")
	refused, ok := errors.AsType[*place.Refused](err)
	if !ok || !strings.Contains(refused.Output, "already exists") || !strings.HasPrefix(refused.Error(), "the remote refused the push: ") {
		t.Errorf("a tag that the remote has already: %v", err)
	}
	if is, _ := repo.IsTagged(t.Context(), "v2"); is {
		t.Error("the tag that was refused stayed here")
	}

	// It is no answer of the remote when there is none.
	must(t, os.Rename(origin, origin+"-gone"))
	err = repo.MakeTag(t.Context(), "v3", commit, message)
	if _, ok := errors.AsType[*place.Refused](err); err == nil || ok {
		t.Errorf("a remote that is not there: %v", err)
	}
	if is, _ := repo.IsTagged(t.Context(), "v3"); is {
		t.Error("the tag that was not sent stayed here")
	}
}

func TestRepository_Release(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the commands are written for sh")
	}
	folder := testrepo.New(t, "a.txt", "a\n")
	repo := computer.New().Repository(folder)
	if out, err := repo.Release(t.Context(), "cat a.txt && echo made > made.txt"); out != "a" || err != nil {
		t.Errorf("the command says %q (%v)", out, err)
	}
	if _, err := os.Stat(filepath.Join(folder, "made.txt")); err != nil {
		t.Errorf("it did not run in the folder: %v", err)
	}
	if out, err := repo.Release(t.Context(), "echo checks are red; exit 3"); out != "checks are red" || err == nil {
		t.Errorf("a command that fails says %q (%v)", out, err)
	}
}

// What cannot be read is an error that names the folder, and never an empty answer.
func TestRepository_PastOfAFolderInNoRepository(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	repo, ctx := computer.New().Repository(folder), t.Context()
	some := strings.Repeat("a", 40)
	_, tags := repo.Tags(ctx, "")
	_, with := repo.TagsWith(ctx, []string{"v1"}, some)
	_, commits := repo.CommitsIn(ctx, place.Range{To: some, Without: []string{some}}, 9)
	_, whole := repo.CommitsIn(ctx, place.Range{To: some}, 9)
	_, count := repo.CountIn(ctx, place.Range{To: some})
	_, named := repo.CountIn(ctx, place.Range{To: "main"})
	_, hashes := repo.Hashes(ctx)
	_, texts := repo.TextsIn(ctx, some, "docs", ".md")
	_, touched := repo.Touched(ctx, 9)
	_, tips := repo.Tips(ctx, "main")
	_, writers := repo.Writers(ctx, "a.txt", 1, 1, "")
	for i, err := range []error{tags, with, commits, whole, count, named, hashes, texts, touched, tips, writers} {
		if err == nil || !strings.Contains(err.Error(), folder) {
			t.Errorf("question %d: %v", i, err)
		}
	}
	if _, err := repo.FilesAt(ctx, some); err == nil {
		t.Error("a folder without a repository has the files of a commit")
	}
	if _, _, err := repo.Patch(ctx, some, some); err == nil {
		t.Error("a folder without a repository has a change")
	}
	if repo.IsIn(ctx, some, some+"a") || repo.IsOn(ctx, some, "main") || repo.IsSent(ctx, some, "main") {
		t.Error("a folder without a repository has a commit")
	}
	if got := repo.Main(ctx); got != "main" {
		t.Errorf("the main branch is %q", got)
	}
}
