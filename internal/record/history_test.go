// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package record_test

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) repo { return repo{t, testrepo.New(t, "a.txt", "a\n")} }

func (r repo) git(args ...string) string {
	r.t.Helper()
	out, err := exec.CommandContext(r.t.Context(), "git", append([]string{"-C", r.dir}, args...)...).CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit makes a commit with this message, and a file of its own.
func (r repo) commit(message string) string {
	r.t.Helper()
	r.git("commit", "-q", "--allow-empty", "-m", message)
	return r.git("rev-parse", "HEAD")
}

// says is the record of a task with this digit.
func says(digit, by, rest string) string {
	lines := "\n\nTask: " + strings.Repeat(digit, 8) + " Task " + digit
	if by != "" {
		lines += "\nAccepted-by: " + by
	}
	if rest != "" {
		lines += "\n" + rest
	}
	return lines
}

func (r repo) read(from string, only record.Only) record.Page {
	r.t.Helper()
	page, err := record.Read(r.t.Context(), computer.New(), r.dir, record.Question{From: cmp.Or(from, r.git("rev-parse", "HEAD")), Only: only})
	if err != nil {
		r.t.Fatal(err)
	}
	return page
}

// in returns a short text for each change on a page.
func in(page record.Page) []string {
	list := []string{}
	for _, c := range page.Changes {
		text := c.Title
		if c.Commits != 1 {
			text += fmt.Sprintf(" x%d", c.Commits)
		}
		if c.Pull != 0 {
			text += fmt.Sprintf(" #%d", c.Pull)
		}
		for _, e := range c.Entries {
			text += " [" + strings.Join(append([]string{e.Title, e.By, e.Tested}, e.Except...), "|") + "]"
		}
		list = append(list, text)
	}
	return list
}

func want(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("the page has\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// history has each way in which a change gets onto a branch.
func history(t *testing.T) repo {
	r := newRepo(t)
	r.git("tag", "v0.1.0")
	r.commit("signs: a parser" + says("1", "", ""))
	r.commit("signs: count them" + says("1", "Anna Berg", "Tested: by an agent"))
	r.git("tag", "v0.2.0")
	r.git("checkout", "-q", "-b", "report")
	r.commit("report: months" + says("2", "Anna Berg", "Exception: no review (a typo)"))
	r.commit("report: years" + says("2", "Kim Lee", ""))
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #7 from octo/report\n\nA report of the month", "report")
	r.commit("Two at once (#9)\n\n* one" + says("3", "automation", "Tested: `make check`") + "\n\n* two" + says("4", "automation", ""))
	r.commit("by hand")
	return r
}

func TestRead(t *testing.T) {
	t.Parallel()
	r := history(t)
	hand, joined := "by hand", "Two at once #9 [Task 3|automation|`make check`] [Task 4|automation|]"
	merged, pushed := "A report of the month x2 #7 [Task 2|Kim Lee||no review (a typo)]", "signs: count them x2 [Task 1|Anna Berg|by an agent]"
	for only, list := range map[record.Only][]string{
		"":                    {hand, joined, merged, pushed, "init"},
		record.OnlyAutomation: {joined},
		record.OnlyUntested:   {joined, merged},
		record.OnlyExcept:     {merged},
		record.OnlyUnsaid:     {hand, "init"},
	} {
		page := r.read("", only)
		want(t, in(page), list)
		if page.Next != "" {
			t.Errorf("%q goes on at %s", only, page.Next)
		}
	}
	page := r.read("", "")
	if c := page.Changes[3]; c.Commit != r.git("rev-parse", "v0.2.0") || c.CameWith != c.Commit || c.Author == "" || c.At.IsZero() {
		t.Errorf("the commit, its author or its time is wrong: %+v", c)
	}
	page, err := record.Read(t.Context(), computer.New(), r.dir, record.Question{From: page.Changes[1].Commit, Without: []string{"v0.2.0"}})
	if err != nil {
		t.Fatal(err)
	}
	want(t, in(page), []string{joined, merged})
}

// A merge that nobody wrote a word about is not a change. What it has brought is, and it is on
// the branch with the merge.
func TestRead_AMergeWithoutAName(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	merge := func(branch string) string {
		r.git("checkout", "-q", "main")
		r.git("merge", "-q", "--no-ff", "--no-edit", branch)
		return r.git("rev-parse", "HEAD")
	}
	r.git("checkout", "-q", "-b", "side")
	r.commit("feat: a page")
	r.git("checkout", "-q", "-b", "deeper")
	r.commit("by hand")
	r.git("checkout", "-q", "side")
	r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #3 from octo/deeper", "deeper")
	r.commit("signs: a parser" + says("1", "", ""))
	landed := r.commit("signs: count them" + says("1", "Anna Berg", "Tested: by an agent"))
	first := merge("side")
	r.git("checkout", "-q", "-b", "next")
	next := r.commit("fix!: the port")
	second := merge("next")
	page := r.read("", "")
	want(t, in(page), []string{"fix!: the port", "signs: count them x2 [Task 1|Anna Berg|by an agent]", "Merge pull request #3 from octo/deeper #3", "feat: a page", "init"})
	for i, with := range []string{second, first, first, first} {
		if page.Changes[i].CameWith != with {
			t.Errorf("%s came with %s, want %s", page.Changes[i].Title, page.Changes[i].CameWith, with)
		}
	}
	if c := page.Changes[0]; c.Commit != next || c.Kind != "fix" || !c.Breaking {
		t.Errorf("the newest change is %+v", c)
	}
	if c := page.Changes[1]; c.Commit != landed || c.Kind != "signs" || c.Breaking {
		t.Errorf("the landing is %+v", c)
	}
	want(t, []string{r.of("HEAD")}, []string{"Merge branch 'next': "})
}

// Where commits have no record, the landings that are known here hold them together.
func TestRead_ALandingThatIsKnownHere(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	base := r.git("rev-parse", "HEAD")
	r.commit("feat: a parser")
	tip := r.commit("docs: count them")
	r.commit("by hand")
	page, err := record.Read(t.Context(), computer.New(), r.dir, record.Question{From: r.git("rev-parse", "HEAD"), Landings: []record.Landing{{Base: base, Tip: tip}}})
	if err != nil {
		t.Fatal(err)
	}
	want(t, in(page), []string{"by hand", "docs: count them x2", "init"})
	if c := page.Changes[1]; c.Kind != "feat" {
		t.Errorf("a landing with a feature is of the kind %q", c.Kind)
	}
}

// A page ends where the next one begins, also in the middle of a landing of many commits.
func TestRead_GoesOn(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	var stream strings.Builder // git makes hundreds of commits from it in one go
	add := func(message string) {
		fmt.Fprintf(&stream, "commit refs/heads/main\ncommitter A <a@example.com> 1700000000 +0000\ndata %d\n%s\n", len(message), message)
	}
	stream.WriteString("reset refs/heads/main\nfrom " + r.git("rev-parse", "HEAD") + "\n\n")
	wants := []string{"init"}
	for i := range 170 {
		add(fmt.Sprintf("change %d", i))
		wants = append(wants, fmt.Sprintf("change %d", i))
	}
	for i := range 700 { // more than are read in one step
		add(fmt.Sprintf("part %d%s", i, says("1", "", "")))
	}
	add("the whole" + says("1", "Anna Berg", ""))
	r.feed("fast-import", stream.String())
	r.git("reset", "-q", "--hard", "main")

	var got []string
	parts, from := 0, ""
	for pages := 1; ; pages++ {
		page := r.read(from, "")
		for _, c := range page.Changes {
			if strings.HasPrefix(c.Title, "part ") || c.Title == "the whole" {
				parts += c.Commits
				continue
			}
			got = append([]string{c.Title}, got...)
		}
		if from = page.Next; from == "" {
			if pages < 2 {
				t.Errorf("171 changes are on %d pages", pages)
			}
			break
		}
	}
	want(t, got, wants)
	if parts != 701 {
		t.Errorf("the landing has %d commits, want 701", parts)
	}
	want(t, in(r.read("", record.OnlyUnsaid))[:2], []string{"change 169", "change 168"})
}

func (r repo) feed(command, input string) {
	r.t.Helper()
	cmd := exec.CommandContext(r.t.Context(), "git", "-C", r.dir, command, "--quiet", "--force")
	cmd.Stdin = strings.NewReader(input)
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %s: %v\n%s", command, err, out)
	}
}

func TestRead_WhatCannotBeAsked(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	head := r.git("rev-parse", "HEAD")
	for _, q := range []record.Question{{From: "--all"}, {From: "HEAD"}, {From: head, Only: "mine"}} {
		if _, err := record.Read(t.Context(), computer.New(), r.dir, q); !errors.Is(err, record.ErrQuestion) {
			t.Errorf("%+v: %v", q, err)
		}
	}
	if _, err := record.Read(t.Context(), computer.New(), r.dir, record.Question{From: strings.Repeat("a", 40)}); err == nil {
		t.Error("a commit that is not there has a history")
	}
	if err := os.Rename(filepath.Join(r.dir, ".git"), filepath.Join(r.dir, "gone")); err != nil {
		t.Fatal(err)
	}
	if _, err := record.Read(t.Context(), computer.New(), r.dir, record.Question{From: head}); err == nil || errors.Is(err, record.ErrQuestion) {
		t.Errorf("a folder without a repository: %v", err)
	}
}

// of returns a change as a short text: what it is, its message, and the files it changes.
func (r repo) of(ref string) string {
	r.t.Helper()
	whole, err := record.Of(r.t.Context(), computer.New(), r.dir, r.git("rev-parse", ref))
	if err != nil {
		r.t.Fatal(err)
	}
	text := in(record.Page{Changes: []record.Change{whole.Change}})[0]
	if whole.Release != "" {
		text += " in " + whole.Release
	}
	for line := range strings.SplitSeq(whole.Patch, "\n") {
		if name, found := strings.CutPrefix(line, "+++ b/"); found {
			text += " +" + name
		}
	}
	return text + ": " + strings.ReplaceAll(whole.Text, "\n", " ")
}

// TestOf reads each way in which a change gets onto a branch with all that it brought: the
// commits of one landing together, and those of a pull request.
func TestOf(t *testing.T) {
	t.Parallel()
	r := newRepo(t)
	add := func(name, message string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(r.dir, name), []byte(name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r.git("add", name)
		r.commit(message)
	}
	add("one.go", "signs: a parser"+says("1", "", ""))
	add("two.go", "signs: count them\n\nEach line has its number."+says("1", "Anna Berg", ""))
	r.git("tag", "v0.2.0")
	r.git("checkout", "-q", "-b", "report")
	add("months.go", "report: months")
	add("years.go", "report: years")
	r.git("checkout", "-q", "main")
	r.git("merge", "-q", "--no-ff", "-m", "Merge pull request #7 from octo/report\n\nA report of the month\n\nWith a page for each.", "report")
	add("hand.go", "by hand")
	for ref, want := range map[string]string{
		"HEAD":   "by hand +hand.go: ",
		"HEAD~1": "A report of the month x2 #7 +months.go +years.go: With a page for each.",
		"v0.2.0": "signs: count them x2 [Task 1|Anna Berg|] in v0.2.0 +one.go +two.go: Each line has its number.",
		"HEAD~4": "init in v0.2.0 +a.txt: ",
	} {
		if got := r.of(ref); got != want {
			t.Errorf("%s is\n%s\nwant\n%s", ref, got, want)
		}
	}
	for _, unknown := range []string{"HEAD", "--all", strings.Repeat("0", 40)} {
		if _, err := record.Of(t.Context(), computer.New(), r.dir, unknown); !errors.Is(err, record.ErrNoCommit) {
			t.Errorf("%q: %v", unknown, err)
		}
	}
}
