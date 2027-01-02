// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
)

// passed are reviewers that find nothing.
func passed(n int) rule { return reviewers(slices.Repeat([]reply{says(passes)}, n)...) }

// saw is the turn of a lead that has looked at the whole and shows how.
func saw(text string) reply { return edits(text, "$WALLFACER_TASK_DIR/seen.txt", "") }

// built is the turn of a part that writes a file and shows what its lead wants to have checked.
func built(text, name, content string) reply { return shown(edits(text, name, content)) }

// shown has an agent show again what its lead wants to have checked.
func shown(r reply) reply {
	files := maps.Clone(r.Files)
	if files == nil {
		files = map[string]string{}
	}
	files["$WALLFACER_TASK_DIR/evidence/evidence.json"] =
		fmt.Sprintf(`{"requirements": [{"given": 1, "by": "output", "run": "true", "after": %q}]}`, fmt.Sprint(r.Stdout, r.Files, r.Git))
	r.Files = files
	return r
}

// change is a plan with parts that change files at the same time.
func change(names ...string) string {
	list := make([]string, len(names))
	for i, name := range names {
		list[i] = fmt.Sprintf(`{"name": %q, "do": "write the %[1]s", "done": ["The %[1]s works"]}`, name)
	}
	return `{"parts": [` + strings.Join(list, ", ") + `]}`
}

// splitWork has the agent of a new task split its work, whose files are in a workspace that lands
// here.
func splitWork(t *testing.T, first reply, folders ...string) (b *bench, lead *store.Task) {
	t.Helper()
	b = serverIn(t, shipsFrom(t, here, folders...), nil)
	lead = b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "import and export", FlowID: "implement-in-parts"})
	b.follow(among(rule{Replies: []reply{first}}))
	return b, b.run(lead)
}

// begins has the agent of a part work.
func (b *bench) begins(lead *store.Task, name string) {
	b.t.Helper()
	part := b.part(lead, name)
	if err := b.store.UpdateTaskStatus(context.Background(), part.ID, store.TaskStatusInProgress); err != nil {
		b.t.Fatal(err)
	}
	b.RunBackground(part.ID)
}

func (b *bench) works(name string) {
	b.t.Helper()
	runner.WaitUntil(b.t, name+" works", func() bool { return len(b.launchedWith(fmt.Sprintf("Your part is %q", name))) == 1 })
}

func (b *bench) becomes(lead *store.Task, name string, status store.TaskStatus) {
	b.t.Helper()
	runner.WaitUntil(b.t, name+" is "+string(status), func() bool { return b.part(lead, name).Status == status })
}

// writesTo writes to a part as its lead does.
func (b *bench) writesTo(lead *store.Task, name, text string) {
	b.t.Helper()
	m := store.Message{From: store.Sender{Kind: store.FromTask, Task: lead.ID, Part: "lead"}, Text: text}
	if _, err := b.store.Post(context.Background(), b.part(lead, name).ID, m); err != nil {
		b.t.Fatal(err)
	}
}

// heard returns all that agents were told that has a text in it.
func (b *bench) heard(text string) string {
	b.t.Helper()
	return strings.Join(b.launchedWith(text), "\n")
}

// filesIn returns the content of some files of a folder, with a line between them.
func filesIn(dir string, names ...string) string {
	var all []string
	for _, name := range names {
		all = append(all, readFile(filepath.Join(dir, name)))
	}
	return strings.Join(all, "\n")
}

// Two parts change files at the same time, and a third builds on them. Each is reviewed and merged
// into the working copy of the task, which lands as one line of commits. Nothing else is left of them.
func TestParts_ChangeFiles(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	first := plans("I split it.", `{"parts": [
		{"name": "import", "do": "read it", "done": ["It is read"]},
		{"name": "export", "do": "write it", "done": ["It is written"], "review": "consensus"},
		{"name": "docs", "do": "describe both", "done": ["Both are there"], "after": ["import", "export"]}]}`)
	first.Files["format.txt"] = "format"
	b, lead := splitWork(t, first, repo)
	b.atLanding(hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"opus", "sonnet", "haiku"}})
	if err := b.PutFilesAway(context.Background(), lead.ID); err != nil { // as a person can who needs the space
		t.Fatal(err)
	}
	docs := built("It is described", "docs.txt", "docs")
	docs.Git = [][]string{{"cat-file", "-e", "HEAD:format.txt"}, {"cat-file", "-e", "HEAD:import.txt"}, {"cat-file", "-e", "HEAD:export.txt"}}
	b.follow(among(passed(5),
		thePart("import", built("It is read", "import.txt", "import")), thePart("export", built("It is written", "export.txt", "export")), thePart("docs", docs),
		rule{Replies: []reply{saw("import, export and docs work")}},
	))
	b.carry()
	b.wantParts(lead, "import: done, export: done, docs: done")
	copied := lead.WorktreePaths[repo]
	if got := filesIn(copied, "format.txt", "import.txt", "export.txt", "docs.txt"); got != "format\nimport\nexport\ndocs" {
		t.Errorf("the working copy of the task has %q", got)
	}
	for name, reviewers := range map[string]int{"import": 1, "export": 3, "docs": 1} {
		part := b.part(lead, name)
		if run, _ := part.Reviewed(); outcomes(part) != "Review: passed" || len(run.Answers) != reviewers {
			t.Errorf("%s has %s by %d reviewers", name, outcomes(part), len(run.Answers))
		}
		if got := git(t, repo, "diff", "--name-only", part.BaseCommitHashes[repo], part.CommitHashes[repo]); got != name+".txt" {
			t.Errorf("%s is on record with changes to %q", name, got)
		}
		if refs := git(t, repo, "for-each-ref"); strings.Contains(refs, part.ID.String()) || exists(filepath.Join(b.cfg.WorktreesDir, part.ID.String())) {
			t.Errorf("something is left of the copy of %s: %s", name, refs)
		}
	}
	if is := b.stateOf(lead)["docs"]; is.State != "done" || len(is.Commits) != 1 || len(is.Copies) > 0 {
		t.Errorf("the lead reads %+v", is)
	}
	wantIn(t, "what a part is told", b.heard(`Your part is "import"`), "your changes are merged into the task when your part is done", "\n1. It is read")

	git(t, repo, "gc", "-q", "--prune=now")
	b.atLanding()
	if got := b.land(lead); got.Status != store.TaskStatusDone || len(got.CommitHashes) != 1 {
		t.Fatalf("the task is %s: %+v", got.Status, got.Landing)
	}
	linear(t, repo, "main")
	if got := history(t, repo, "main"); len(got) != 5 { // the first one, that of the task and one of each part
		t.Errorf("main has the commits %q", got)
	}
	if got := git(t, repo, "for-each-ref", "--format=%(refname)", "refs/heads"); got != "refs/heads/main" || filesIn(repo, "docs.txt") != "docs" {
		t.Errorf("the repository has the branches %q", got)
	}
}

// A task that is made of parts is not finished before its agent has shown the whole.
func TestParts_TheWholeIsShown(t *testing.T) {
	t.Parallel()
	b, lead := splitWork(t, plans("I split it.", change("import", "export")), runner.NewRepo(t))
	b.follow(among(passed(2),
		thePart("import", built("It is read", "import.txt", "import")), thePart("export", built("It is written", "export.txt", "export")),
		rule{Match: "Files have changed, and this is missing in", Replies: []reply{saw("I have run both")}}, rule{Replies: []reply{says("both are there")}},
	))
	b.carry()
	if got := b.task(lead); *got.Result != "both are there" || len(b.launchedWith("Files have changed, and this is missing in")) != 1 {
		t.Errorf("the task ends with %q, and its agent was asked %d times to show the whole", *got.Result, len(b.launchedWith("Files have changed, and this is missing in")))
	}
}

// keepsBoth is the turn of a part that puts its work on that of the lead in a folder, and keeps both
// sides of each conflict.
func (b *bench) keepsBoth(lead *store.Task, name, folder string) reply {
	b.t.Helper()
	attributes := filepath.Join(b.t.TempDir(), "attributes")
	writeFile(b.t, attributes, "* merge=union\n")
	dir := filepath.Join(b.cfg.WorktreesDir, b.part(lead, name).ID.String(), filepath.Base(lead.WorktreePaths[folder]))
	r := says("I kept both")
	r.Git = [][]string{
		{"-C", dir, "fetch", "-q", lead.WorktreePaths[folder], "HEAD"},
		{"-C", dir, "-c", "core.attributesFile=" + filepath.ToSlash(attributes), "rebase", "-q", "FETCH_HEAD"},
	}
	return shown(r)
}

// sameLine is a split in two parts that change the same line of format.txt. "export" has begun
// before "import" was merged, and holds.
func sameLine(t *testing.T, repo string, onConflict func(b *bench, lead *store.Task) []reply, rest ...reply) (b *bench, lead *store.Task) {
	t.Helper()
	first := plans("I split it.", change("import", "export"))
	first.Files["format.txt"] = "format\n"
	b, lead = splitWork(t, first, repo)
	b.follow(among(passed(3), rule{Match: conflictPrompt, Replies: onConflict(b, lead)},
		thePart("import", built("It is read", "format.txt", "format of import\n")),
		thePart("export", held(built("It is written", "format.txt", "format of export\n"))),
		rule{Replies: rest},
	))
	b.begins(lead, "export")
	b.works("export")
	b.begins(lead, "import")
	b.becomes(lead, "import", store.TaskStatusDone)
	b.release()
	b.settle()
	return b, lead
}

// The second of two parts that change one line is told so, and brings both changes together.
func TestParts_ThatChangeTheSame(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, lead := sameLine(t, repo, func(b *bench, lead *store.Task) []reply {
		return []reply{b.keepsBoth(lead, "export", repo)}
	}, saw("both work"))
	if part := b.part(lead, "export"); part.Status != store.TaskStatusWaiting || part.Part.Returns != 1 || part.CommitHashes != nil {
		t.Errorf("the second part is %s after %d returns, at %v", part.Status, part.Part.Returns, part.CommitHashes)
	}
	if got := filesIn(lead.WorktreePaths[repo], "format.txt"); got != "format of import\n" {
		t.Errorf("the working copy of the task has %q before the two fit", got)
	}
	b.carry()
	b.wantParts(lead, "import: done, export: done")
	if got := filesIn(lead.WorktreePaths[repo], "format.txt"); got != "format of import\nformat of export\n" {
		t.Errorf("the working copy of the task has %q, want both lines", got)
	}
	part := b.part(lead, "export")
	reviews := b.launchedWith(reviewPrompt)
	if outcomes(part) != "Review: passed" || len(reviews) != 3 {
		t.Fatalf("the second part has %q, and there were %d reviews, want what it has brought together reviewed too", outcomes(part), len(reviews))
	}
	wantIn(t, "what the last review is about", reviews[2], "diff --stat "+part.BaseCommitHashes[repo])
	if changed := git(t, repo, "diff", "-U0", part.BaseCommitHashes[repo], part.CommitHashes[repo]); strings.Contains(changed, "+format of import") {
		t.Errorf("the work of the first part is on record as that of the second:\n%s", changed)
	}
	wantIn(t, "what the second part hears", b.heard(conflictPrompt), "'the work of the lead'", "- format.txt")
	wantIn(t, "the timeline", b.events(part, store.EventTypeSystem), "The work conflicts with the work of the lead")
	linear(t, lead.WorktreePaths[repo], "HEAD")
}

// Work that does not fit the third time waits for the lead, which has nothing of it and can read
// what is against it. What the lead writes has the part try again.
func TestParts_ThatNeverFit(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, lead := sameLine(t, repo, func(*bench, *store.Task) []reply { return []reply{says("It is all right"), says("It is all right")} },
		says("I shall look into it"), says("I shall look into it"))
	b.carry()
	b.wantParts(lead, "import: done, export: waiting")
	if n := len(b.launchedWith(reviewPrompt)); n != 2 {
		t.Errorf("there were %d reviews, want none of files that have passed", n)
	}
	if got := filesIn(lead.WorktreePaths[repo], "format.txt"); got != "format of import\n" {
		t.Errorf("the working copy of the task has %q", got)
	}
	wantIn(t, "what the lead hears", b.heard("- export is blocked, because its work did not fit that of the task several times"), "against.md")
	is := b.stateOf(lead)["export"]
	if is.State != "blocked" || len(is.Copies) != 1 {
		t.Errorf("the lead reads %+v", is)
	}
	wantIn(t, "what is against the part", readFile(is.Against), conflictPrompt, "- format.txt")

	b.follow(among(passed(1), rule{Match: "Keep both lines.", Replies: []reply{b.keepsBoth(lead, "export", repo)}}, rule{Replies: []reply{saw("both work")}}))
	b.writesTo(lead, "export", "Keep both lines.")
	b.carry()
	b.wantParts(lead, "import: done, export: done")
	if now := b.stateOf(lead)["export"]; now.Against != "" || exists(is.Against) {
		t.Errorf("against the part is still %q, and its file is there: %v", now.Against, exists(is.Against))
	}
}

// No file changes under an agent that works: what has passed meanwhile arrives after its turn.
func TestParts_AreMergedBetweenTheTurnsOfTheLead(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, lead := splitWork(t, plans("I split it.", change("import", "export")), repo)
	b.follow(among(passed(1),
		thePart("import", built("It is read", "import.txt", "import")),
		rule{Match: "How far is it?", Replies: []reply{held(edits("I wrote it down", "notes.txt", "notes"))}},
	))
	b.say(lead, "How far is it?")
	runner.WaitUntil(t, "the lead works", func() bool { return len(b.launchedWith("How far is it?")) == 1 })
	b.begins(lead, "import")
	b.becomes(lead, "import", store.TaskStatusCommitting)
	runner.WaitUntil(t, "only the lead works", func() bool { return len(b.PendingGoroutines()) == 1 })
	copied := lead.WorktreePaths[repo]
	if b.part(lead, "import").Status != store.TaskStatusCommitting || exists(filepath.Join(copied, "import.txt")) {
		t.Error("the work of the part arrives while the lead works")
	}
	b.release()
	b.settle()
	b.wantParts(lead, "import: done, export: backlog")
	if got := filesIn(copied, "import.txt", "notes.txt"); got != "import\nnotes" {
		t.Errorf("the working copy of the task has %q", got)
	}
}

// Work in several folders arrives in all of them or in none.
func TestParts_ArriveInAllFoldersOrInNone(t *testing.T) {
	t.Parallel()
	one, two := runner.NewRepo(t), runner.NewRepo(t)
	b, lead := splitWork(t, plans("I split it.", change("import", "export")), one, two)
	in := func(name, folder, file string) string {
		return filepath.Join(b.cfg.WorktreesDir, b.part(lead, name).ID.String(), filepath.Base(lead.WorktreePaths[folder]), file)
	}
	imports, exports := says("It is read"), says("It is written")
	imports.Files = map[string]string{in("import", two, "same.txt"): "import\n"}
	exports.Files = map[string]string{in("export", one, "new.txt"): "export\n", in("export", two, "same.txt"): "export\n"}
	both := b.keepsBoth(lead, "export", two)
	b.follow(among(passed(3), rule{Match: conflictPrompt, Replies: []reply{both}}, thePart("import", shown(imports)), thePart("export", held(shown(exports))), rule{Replies: []reply{saw("both work")}}))
	b.begins(lead, "export")
	b.works("export")
	b.begins(lead, "import")
	b.becomes(lead, "import", store.TaskStatusDone)
	b.release()
	b.settle()
	if part := b.part(lead, "export"); part.Part.Returns != 1 || exists(filepath.Join(lead.WorktreePaths[one], "new.txt")) {
		t.Errorf("the part has come back %d times, and its work is there: %v", part.Part.Returns, exists(filepath.Join(lead.WorktreePaths[one], "new.txt")))
	}
	b.carry()
	b.wantParts(lead, "import: done, export: done")
	if got := filesIn(lead.WorktreePaths[one], "new.txt") + filesIn(lead.WorktreePaths[two], "same.txt"); got != "export\nimport\nexport\n" {
		t.Errorf("the working copies of the task have %q", got)
	}
	if part := b.part(lead, "export"); len(part.CommitHashes) != 2 {
		t.Errorf("the part is on record with %v", part.CommitHashes)
	}
}

// Parts work in copies of a folder without git too, whose changes arrive as files. Two that change
// one file are brought together by the agent of the second.
func TestParts_InAFolderWithoutGit(t *testing.T) {
	t.Parallel()
	plain := t.TempDir()
	writeFile(t, filepath.Join(plain, "same.txt"), "old\n")
	b, lead := splitWork(t, plans("I split it.", change("import", "export")), plain)
	imports, exports := built("It is read", "same.txt", "import\n"), built("It is written", "same.txt", "export\n")
	imports.Files["import.txt"] = "import"
	b.follow(among(passed(3),
		rule{Match: "Bring both changes together in your files.", Replies: []reply{built("I kept both", "same.txt", "import\nexport\n")}},
		thePart("import", imports), thePart("export", held(exports)), rule{Replies: []reply{saw("both work")}},
	))
	b.begins(lead, "export")
	b.works("export")
	b.begins(lead, "import")
	b.becomes(lead, "import", store.TaskStatusDone)
	b.release()
	b.settle()
	if got := filesIn(lead.WorktreePaths[plain], "same.txt", "import.txt"); got != "import\n\nimport" {
		t.Errorf("the copy of the task has %q after the first part", got)
	}
	b.carry()
	b.wantParts(lead, "import: done, export: done")
	if got := filesIn(lead.WorktreePaths[plain], "same.txt"); got != "import\nexport\n" {
		t.Errorf("the copy of the task has %q, want both", got)
	}
	wantIn(t, "the change of the first part", b.part(lead, "import").SnapshotDiffs[plain], "+import", "import.txt")
	if got := b.land(lead); got.Status != store.TaskStatusDone || filesIn(plain, "same.txt", "import.txt") != "import\nexport\n\nimport" {
		t.Errorf("the task is %s, and the folder has %q", got.Status, filesIn(plain, "same.txt", "import.txt"))
	}
}

// Work that fails its review three times is not merged. Its lead reads why, and what it writes has
// the part be reviewed again. A lead that only says that the task is done changes nothing.
func TestParts_ThatFailTheirReview(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, lead := splitWork(t, plans("I split it.", change("import", "export")), repo)
	cancelled := b.part(lead, "export")
	if err := b.store.CancelTask(context.Background(), cancelled.ID); err != nil {
		t.Fatal(err)
	}
	b.follow(among(reviewers(says(fails), says(fails), says(fails)),
		thePart("import", built("It is read", "import.txt", "1")),
		rule{Match: "A review has found this", Replies: []reply{built("Now it is", "import.txt", "2"), built("Now it is", "import.txt", "3")}},
		rule{Replies: []reply{says("It is done"), says("It is done")}},
	))
	b.carry()
	b.wantParts(lead, "import: waiting, export: cancelled")
	if part := b.part(lead, "import"); outcomes(part) != "Review: failed" || exists(filepath.Join(lead.WorktreePaths[repo], "import.txt")) {
		t.Errorf("the part has %s, and its work is in the task: %v", outcomes(part), exists(filepath.Join(lead.WorktreePaths[repo], "import.txt")))
	}
	wantIn(t, "what the lead hears", b.heard("- import is blocked"), "because its work has failed its review several times")
	wantIn(t, "what is against the part", readFile(b.stateOf(lead)["import"].Against), "The name is cut at a comma")

	b.follow(among(passed(1), rule{Match: "A comma ends a name here.", Replies: []reply{built("It is described", "import.txt", "4")}}, rule{Replies: []reply{saw("it works")}}))
	b.writesTo(lead, "import", "A comma ends a name here.")
	b.carry()
	b.wantParts(lead, "import: done, export: cancelled")
}

// withoutBad is a turn that takes the file bad.txt out of the work.
func withoutBad() reply {
	r := says("I put it right")
	r.Git = [][]string{{"rm", "-q", "-f", "--cached", "bad.txt"}, {"clean", "-fdq", "bad.txt"}}
	return shown(r)
}

// A part whose commit is refused puts it right, and three times are enough. The same work that
// nobody can commit calls the lead.
func TestParts_ThatCannotBeCommitted(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, lead := splitWork(t, plans("I split it.", change("import", "export")), repo)
	inHook(t, repo, "pre-commit", "test ! -e bad.txt || { echo no bad files; exit 1; }")
	better := withoutBad()
	b.follow(among(passed(1),
		thePart("import", built("It is read", "import.txt", "import")), thePart("export", built("It is written", "bad.txt", "export")),
		rule{Match: "Your part is merged from its last commit, but", Replies: []reply{says("No"), says("No"), says("No")}},
		rule{Replies: []reply{says("I shall look into it"), says("I shall look into it")}},
	))
	b.carry()
	b.wantParts(lead, "import: done, export: waiting")
	if got := b.part(lead, "export"); got.Turns != 3 || len(got.Hooks) > 0 {
		t.Errorf("the part has had %d turns, and its review %s", got.Turns, outcomes(got))
	}
	wantIn(t, "what the lead hears", b.heard("- export is blocked"), "because its work cannot be committed or merged")
	wantIn(t, "what the part hears", b.heard("Your part is merged from its last commit, but"), "no bad files")

	add := built("I made another", "export.txt", "export")
	b.follow(among(passed(1), rule{Match: "Name it export.txt.", Replies: []reply{add}},
		rule{Match: "Your part is merged from its last commit, but", Replies: []reply{better}}, rule{Replies: []reply{saw("both work")}}))
	b.writesTo(lead, "export", "Name it export.txt.")
	b.carry()
	b.wantParts(lead, "import: done, export: done")
	if copied := lead.WorktreePaths[repo]; filesIn(copied, "export.txt") != "export" || exists(filepath.Join(copied, "bad.txt")) {
		t.Error("the working copy of the task does not have what was put right")
	}
}

// Files that the lead has left without a commit are kept, and it is called when git refuses them.
func TestParts_AreMergedWithWhatTheLeadHasLeft(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, lead := splitWork(t, plans("I split it.", change("import", "export")), repo)
	copied := lead.WorktreePaths[repo]
	inHook(t, repo, "pre-commit", "test ! -e bad.txt || { echo no bad files; exit 1; }")
	writeFile(t, filepath.Join(copied, "bad.txt"), "bad") // as a server leaves it that stops in a turn
	writeFile(t, filepath.Join(copied, "left.txt"), "left")
	better := withoutBad()
	b.follow(among(passed(2),
		thePart("import", built("It is read", "import.txt", "import")), thePart("export", built("It is written", "export.txt", "export")),
		rule{Match: "A part of your task is done, and its work is put on your last commit.", Replies: []reply{better}},
		rule{Replies: []reply{saw("both work")}},
	))
	b.carry()
	b.wantParts(lead, "import: done, export: done")
	if got := filesIn(copied, "left.txt", "import.txt", "export.txt"); got != "left\nimport\nexport" || exists(filepath.Join(copied, "bad.txt")) {
		t.Errorf("the working copy of the task has %q", got)
	}
	wantIn(t, "what the lead hears", b.heard("its work is put on your last commit."), "But git rejects the commit in "+copied, "no bad files")
	if got := git(t, copied, "status", "--porcelain"); got != "" {
		t.Errorf("not committed is %q", got)
	}
}

// A part that changes files has its copy made ready as a task has. When its lead has changed the
// hooks of the repository, the person is asked before any of them runs.
func TestParts_ThatBeginOnOtherHooks(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	command, ran := tracing(t, repo, "true")
	first := plans("I split it.", change("import", "export"))
	first.Files[hookfile.Name] = fileOf(t, hooks.Hooks{hooks.Made: {{Run: command + " made"}}})
	b := asks(t, among(rule{Replies: []reply{first}}), repo)
	lead := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "import and export", FlowID: "implement-in-parts"})
	b.run(lead)
	b.follow(among(passed(2),
		thePart("import", built("It is read", "import.txt", "import")), thePart("export", built("It is written", "export.txt", "export")),
		rule{Replies: []reply{saw("both work")}},
	))
	b.carry()
	for _, name := range []string{"import", "export"} {
		b.wantHeld(b.part(lead, name), hooks.Made, repo)
	}
	if ran() != "" || len(b.launchedWith("This has become of the parts")) > 0 {
		t.Errorf("before the answer %q ran, and the lead was called", ran())
	}

	all, err := b.cfg.WorkspaceManager.ListWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	files, err := b.HookFiles(t.Context(), all[0].DataKey, repo)
	if err != nil || len(files) != 1 {
		t.Fatalf("the person is asked about %d files: %v", len(files), err)
	}
	if err := b.cfg.HookFiles.Allow(files[0]); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"import", "export"} {
		b.goesOn(b.part(lead, name))
	}
	b.carry()
	b.wantParts(lead, "import: done, export: done")
	if ran() != "made,made" {
		t.Errorf("%q ran, want the hook in the copy of each part", ran())
	}
}

// A merge that git fails to do for a reason of its own blocks the part. The lead decides.
func TestParts_WhenGitFails(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, lead := splitWork(t, plans("I split it.", change("import", "export")), repo)
	if err := b.store.CancelTask(context.Background(), b.part(lead, "export").ID); err != nil {
		t.Fatal(err)
	}
	inHook(t, repo, "reference-transaction", "! grep -q "+lead.BranchName)
	b.follow(among(passed(2), thePart("import", built("It is read", "import.txt", "import")), rule{Replies: []reply{says("Hm"), says("Hm")}}))
	b.carry()
	b.wantParts(lead, "import: waiting, export: cancelled")
	wantIn(t, "what the lead hears", b.heard("- import is blocked"), "because its work cannot be committed or merged")
	wantIn(t, "the timeline", b.events(b.part(lead, "import"), store.EventTypeError), "The work could not be merged into the task: ")
	if copied := lead.WorktreePaths[repo]; exists(filepath.Join(copied, "import.txt")) || git(t, copied, "status", "--porcelain") != "" {
		t.Error("half of the work is in the working copy of the task")
	}
}

// A server that starts merges what had passed before it stopped, also when the files were there
// already and only the record was missing.
func TestParts_AreMergedAfterARestart(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := newBench(t, []string{repo}, among())
	lead, copied := b.addWorktreeTask(store.TaskStatusWaiting)
	passedWith := func(name string) (part *store.Task, dir string) {
		part, dir = b.withWorktrees(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{
			Prompt: "do " + name, Title: name, Kind: store.TaskKindPart, Part: &store.Part{Lead: lead.ID, Name: name, Review: hooks.OneReviewer},
		}), store.TaskStatusInProgress)
		commit(t, dir, name+".txt", name)
		if err := b.store.ForceUpdateTaskStatus(context.Background(), part.ID, store.TaskStatusCommitting); err != nil {
			t.Fatal(err)
		}
		return part, dir
	}
	half, dir := passedWith("half")
	passedWith("next")
	base, tip := git(t, dir, "rev-parse", "HEAD~1"), git(t, dir, "rev-parse", "HEAD")
	if err := b.store.LandedIn(context.Background(), half.ID, repo, store.LandedCommits{Base: base, Tip: tip}); err != nil {
		t.Fatal(err)
	}
	git(t, copied, "fetch", "-q", dir, "HEAD")
	git(t, copied, "merge", "-q", "--ff-only", "FETCH_HEAD")
	stop := start(t, b.KeepLine)
	b.becomes(lead, "half", store.TaskStatusDone)
	b.becomes(lead, "next", store.TaskStatusDone)
	stop()
	b.settle()
	if got := b.part(lead, "half"); got.CommitHashes[repo] != tip || got.BaseCommitHashes[repo] != base {
		t.Errorf("the part is on record with %v from %v", got.CommitHashes, got.BaseCommitHashes)
	}
	if got := filesIn(copied, "half.txt", "next.txt"); got != "half\nnext" || git(t, copied, "rev-list", "--count", "HEAD") != "3" {
		t.Errorf("the working copy of the task has %q in %s commits", got, git(t, copied, "rev-list", "--count", "HEAD"))
	}
}

// A review that a restart has cut short goes on without another turn of the agent, whose work was
// committed before.
func TestParts_AreReviewedAfterARestart(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	dir := shipsFrom(t, here, repo)
	b := serverIn(t, dir, nil)
	lead := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "import and export", FlowID: "implement-in-parts"})
	b.follow(among(reviewers(held(says(passes))), thePart("import", built("It is read", "import.txt", "import")), rule{Replies: []reply{plans("I split it.", change("import", "export"))}}))
	b.run(lead)
	b.begins(lead, "import")
	runner.WaitUntil(t, "the reviewer looks", func() bool { return len(b.launchedWith(reviewPrompt)) == 1 })
	b.Shutdown()
	b.store.WaitCompaction()

	next := serverIn(t, dir, among(passed(1)))
	next.RecoverOrphanedTasks(context.Background(), next.store)
	start(t, next.KeepHooks)
	next.becomes(lead, "import", store.TaskStatusDone)
	next.settle()
	if len(next.launchedWith("Your part is")) > 0 {
		t.Error("the agent of the part had another turn")
	}
	if got := filesIn(next.task(lead).WorktreePaths[repo], "import.txt"); got != "import" {
		t.Errorf("the working copy of the task has %q", got)
	}
}
