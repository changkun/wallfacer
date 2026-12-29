// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hookfile_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/workspace"
)

func open(t *testing.T, dir string) *hookfile.Book {
	t.Helper()
	b, err := hookfile.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantState(t *testing.T, b *hookfile.Book, f *hookfile.File, want hookfile.State) {
	t.Helper()
	if got := b.To(f); got != want {
		t.Errorf("the answer to %v is %q, want %q", f.Hooks, got, want)
	}
}

// An answer is about one version in one folder, and stays when the server starts again.
func TestBook_AllowsOneVersion(t *testing.T) {
	t.Parallel()
	dir, folder := t.TempDir(), t.TempDir()
	version := func(command string) *hookfile.File {
		write(t, folder, fmt.Sprintf("hooks: {done: [{run: %s}]}", command))
		return read(t, folder, "")
	}
	first, second := version("first"), version("second")
	b := open(t, dir)
	wantState(t, b, first, hookfile.Asks)
	if before, had := b.Before(folder); had {
		t.Errorf("before the first answer %v was allowed", before)
	}

	must(t, b.Allow(first))
	wantState(t, b, first, hookfile.Allowed)
	wantState(t, b, second, hookfile.Asks)
	elsewhere := t.TempDir()
	write(t, elsewhere, "hooks: {done: [{run: first}]}")
	wantState(t, b, read(t, elsewhere, ""), hookfile.Asks)

	b = open(t, dir)
	wantState(t, b, first, hookfile.Allowed)
	if before, _ := b.Before(folder); len(before[hooks.Done]) != 1 || before[hooks.Done][0].Run != "first" {
		t.Errorf("what was allowed last is %v", before)
	}
	must(t, b.Allow(second))
	wantState(t, b, second, hookfile.Allowed)
	wantState(t, b, first, hookfile.Allowed) // a task that began before still has it
	if before, _ := b.Before(folder); before[hooks.Done][0].Run != "second" {
		t.Errorf("what was allowed last is %v", before)
	}
}

func TestBook_RefusesEveryVersion(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := of(t, "hooks: {done: [{run: first}]}")
	b := open(t, dir)
	must(t, b.Allow(f))
	must(t, b.Refuse(f.Folder))
	wantState(t, b, f, hookfile.Never)
	write(t, f.Folder, "hooks: {done: [{run: second}]}")
	second := read(t, f.Folder, "")
	wantState(t, open(t, dir), second, hookfile.Never)
	must(t, b.Allow(second))
	wantState(t, b, second, hookfile.Allowed)
}

func TestBook_TakesNoFileThatCannotBeUsed(t *testing.T) {
	t.Parallel()
	f := of(t, "hooks: {maed: [{run: make}]}")
	b := open(t, t.TempDir())
	if err := b.Allow(f); !errors.Is(err, hookfile.ErrFault) {
		t.Errorf("a file with a fault is allowed: %v", err)
	}
	wantState(t, b, f, hookfile.Asks)
	must(t, b.Refuse(f.Folder))
	wantState(t, b, f, hookfile.Never)
}

// Without its answers the book asks again. It never takes silence for a yes.
func TestOpen_AnswersThatCannotBeRead(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	f := of(t, "hooks: {done: [{run: make}]}")
	must(t, open(t, dir).Allow(f))
	must(t, os.WriteFile(filepath.Join(dir, "hook-trust.json"), []byte("{"), 0o600))
	b, err := hookfile.Open(dir)
	if err == nil {
		t.Error("nobody hears that the answers are lost")
	}
	wantState(t, b, f, hookfile.Asks)
	must(t, b.Allow(f))
	wantState(t, open(t, dir), f, hookfile.Allowed)

	var none *hookfile.Book
	wantState(t, none, f, hookfile.Asks)
}

// Whose list counts is decided for each moment.
func TestBook_At(t *testing.T) {
	t.Parallel()
	all := hooks.Hooks{hooks.Made: {{Run: "ws"}}, hooks.Done: {{Run: "ws"}}, hooks.Landing: {{Run: "ws"}}}
	f := of(t, "hooks: {done: [{run: file}], landing: []}")
	broken := of(t, "hooks: {doen: []}")
	b := open(t, t.TempDir())
	const held = "held"
	at := func(w workspace.Workspace, folder string, f *hookfile.File) (ran string) {
		for _, moment := range []hooks.Moment{hooks.Made, hooks.Done, hooks.Landing} {
			list, err := b.At(w, folder, f, moment)
			what := "nothing"
			if _, isHeld := errors.AsType[*hookfile.Held](err); isHeld {
				what = held
			} else if len(list) > 0 {
				what = list[0].Run
			}
			ran += string(moment) + ":" + what + " "
		}
		return ran
	}
	check := func(name string, w workspace.Workspace, f *hookfile.File, folder, want string, holds bool) {
		t.Helper()
		if got := at(w, folder, f); got != want {
			t.Errorf("%s: got %s, want %s", name, got, want)
		}
		if got := b.Holds(w, folder, f); got != holds {
			t.Errorf("%s: it is up to an answer: %t", name, got)
		}
	}
	w := workspace.Workspace{Hooks: all}
	own := func(folder string, of hooks.Hooks) workspace.Workspace {
		return workspace.Workspace{Hooks: all, HooksOf: map[string]hooks.Hooks{folder: of}}
	}
	check("no file", w, nil, f.Folder, "made:ws done:ws landing:ws ", false)
	check("a file that nobody has read", w, f, f.Folder, "made:ws done:held landing:held ", true)
	check("one that cannot be used", w, broken, broken.Folder, "made:held done:held landing:held ", true)
	mine := own(f.Folder, hooks.Hooks{hooks.Done: {{Run: "mine"}}, hooks.Landing: {}})
	check("own lists in place of it", mine, f, f.Folder, "made:ws done:mine landing:nothing ", false)
	check("own lists of another folder", own("/other", hooks.Hooks{hooks.Done: {}}), f, f.Folder, "made:ws done:held landing:held ", true)

	late, release := of(t, "hooks: {landed: [{run: file}]}"), of(t, "hooks: {released: [{run: file}]}")
	check("one for after the landing", w, late, late.Folder, "made:ws done:ws landing:ws ", true)
	check("one for releases", w, release, release.Folder, "made:ws done:ws landing:ws ", false)

	must(t, b.Allow(f))
	check("an allowed file", w, f, f.Folder, "made:ws done:file landing:nothing ", false)
	check("own lists and an allowed file", own(f.Folder, hooks.Hooks{hooks.Landing: {{Run: "mine"}}}), f, f.Folder, "made:ws done:file landing:mine ", false)
	must(t, b.Refuse(f.Folder))
	check("a refused file", w, f, f.Folder, "made:ws done:ws landing:ws ", false)
	must(t, b.Refuse(broken.Folder))
	check("one that cannot be used, refused", w, broken, broken.Folder, "made:ws done:ws landing:ws ", false)
}

// Whoever can write to a repository cannot switch the review of the workspace off. Its person can.
func TestBook_At_TheReviewStays(t *testing.T) {
	t.Parallel()
	b := open(t, t.TempDir())
	review := hooks.Hook{Review: hooks.Consensus, All: true}
	w := workspace.Workspace{Hooks: hooks.Hooks{hooks.Landing: {{Run: "ws"}, review}}}
	ran := func(w workspace.Workspace, f *hookfile.File) (list []string) {
		t.Helper()
		all, err := b.At(w, f.Folder, f, hooks.Landing)
		must(t, err)
		for _, h := range all {
			list = append(list, h.Run+string(h.Review))
		}
		return list
	}
	for text, want := range map[string][]string{
		"hooks: {landing: [{run: file}]}": {"file", "consensus"},
		"hooks: {landing: []}":            {"consensus"},
		"hooks: {landing: [{review: debate, rounds: 2, reviewers: [opus]}, {run: file}]}": {"debate", "file"},
		"hooks: {done: []}": {"ws", "consensus"},
	} {
		f := of(t, text)
		if len(f.Hooks[hooks.Landing]) > 0 {
			if _, err := b.At(w, f.Folder, f, hooks.Landing); err == nil {
				t.Errorf("%s runs before it was allowed", text)
			}
		}
		must(t, b.Allow(f))
		for range 2 { // the list of the file stays as it is
			if got := ran(w, f); !slices.Equal(got, want) {
				t.Errorf("%s runs %q, want %q", text, got, want)
			}
		}
		if got := ran(workspace.Workspace{Hooks: w.Hooks, HooksOf: map[string]hooks.Hooks{f.Folder: {hooks.Landing: {}}}}, f); len(got) != 0 {
			t.Errorf("%s: %q runs although the person has switched it off", text, got)
		}
	}
	f := of(t, "hooks: {landing: [{review: debate, rounds: 2, tokens: 9, reviewers: [opus]}]}")
	if h := f.Hooks[hooks.Landing]; f.Fault != "" || len(h) != 1 || h[0].Rounds != 2 || h[0].Tokens != 9 || !slices.Equal(h[0].Reviewers, []string{"opus"}) {
		t.Errorf("the file is read as %+v, %s", h, f.Fault)
	}
	if f := of(t, "hooks: {done: [{review: one}]}"); f.Fault != "neutron.yaml, done, hook 1: Only one review can run, before the merge." {
		t.Errorf("a review at another moment: %q", f.Fault)
	}
}
