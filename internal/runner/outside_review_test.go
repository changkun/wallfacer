// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/attachment"
	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/review"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/workspace"
)

const (
	reviewPrompt = "Review the work on a task."
	passes       = `{"requirements": [], "faults": [], "verdict": "PASS"}`
	fails        = `{"faults": [{"file": "work.txt", "line": 1, "says": "the name is cut at a comma"}], "verdict": "FAIL"}`
)

// one is the review by a single agent.
var one = hooks.Hook{Review: hooks.OneReviewer}

func reviewers(replies ...reply) rule { return rule{Match: reviewPrompt, Replies: replies} }

// votes are what the reviewers of the last review have come to.
func votes(t *testing.T, task *store.Task) (all []hooks.Outcome) {
	t.Helper()
	last, ran := task.Reviewed()
	if !ran {
		t.Fatal("nobody has reviewed the work")
	}
	for _, a := range last.Answers {
		all = append(all, a.Outcome)
	}
	return all
}

func (b *bench) verdict(task *store.Task) review.Verdict {
	b.t.Helper()
	last, _ := task.Reviewed()
	v, err := b.store.Verdict(b.t.Context(), task.ID, last.ID)
	if err != nil {
		b.t.Fatal(err)
	}
	return v
}

// Another agent reviews accepted work before it has its turn. Others land meanwhile, the agent
// of the task puts right what was found, and that is reviewed again.
func TestLandingReview_BeforeTheMerge(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	looks := says("I have read all of it.\n" + fails)
	looks.Hold, looks.Files = true, map[string]string{"mine.txt": "of the reviewer"}
	b := ships(t, here, among(reviewers(looks, says(passes)), rule{Replies: []reply{edits("quoted", "quoted.txt", "yes")}}), repo)
	first := b.addWork("work.txt", "edit")
	b.atLanding(one)
	b.accept(first)
	runner.WaitUntil(t, "the reviewer looks", func() bool { return len(b.taskLaunches()) == 1 })
	b.atLanding()
	second := b.addWork("second.txt", "edit")
	b.accept(second)
	runner.WaitUntil(t, "the second has landed", func() bool { return b.task(second).Status == store.TaskStatusDone })
	if exists(filepath.Join(repo, "work.txt")) {
		t.Error("the first has landed before the review is over")
	}
	b.atLanding(one)
	b.release()
	b.settle()

	got := b.task(first)
	wantDone(t, got)
	if outcomes(got) != "Review: passed" || !slices.Equal(votes(t, got), []hooks.Outcome{hooks.Passed}) {
		t.Errorf("the runs are %s: %+v", outcomes(got), got.Hooks)
	}
	if told := b.told(1); !strings.Contains(told, "A review has found this:\n\n- work.txt:1: The name is cut at a comma.") {
		t.Errorf("the agent is told %q", told)
	}
	if !exists(filepath.Join(repo, "quoted.txt")) || exists(filepath.Join(repo, "mine.txt")) {
		t.Error("the repository has not the work alone")
	}
	if got.UsageBreakdown[store.SandboxActivityReview].CostUSD != 1 {
		t.Errorf("the two reviews cost %+v", got.UsageBreakdown)
	}
}

// Each reviewer has a turn of its own and works at the same time as the others. The vote that was
// lost is there with what it had against the work.
func TestLandingReview_ALostVoteIsKept(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	against := says(fails)
	against.Hold = true
	b := ships(t, here, among(rule{Match: "--model opus", Replies: []reply{held(says(passes))}}, rule{Match: "--model sonnet", Replies: []reply{against}},
		rule{Match: "--model haiku", Replies: []reply{held(says(passes))}}), repo)
	b.atLanding(hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"opus", "sonnet", "haiku"}})
	task := b.addWork("work.txt", "edit")
	b.accept(task)
	runner.WaitUntil(t, "all of them look", func() bool { return len(b.taskLaunches()) == 3 })
	b.release()
	b.settle()

	got := b.task(task)
	wantDone(t, got)
	if want := []hooks.Outcome{hooks.Passed, hooks.Failed, hooks.Passed}; !slices.Equal(votes(t, got), want) {
		t.Errorf("the votes are %v, want %v", votes(t, got), want)
	}
	v := b.verdict(got)
	want := []review.Fault{{File: "work.txt", Line: 1, Says: "The name is cut at a comma."}}
	if v.Outcome != hooks.Passed || len(v.Votes) != 3 || !slices.Equal(v.Votes[1].Faults, want) || v.Votes[0].Faults != nil {
		t.Errorf("the review has found %+v", v)
	}
	run, _ := got.Reviewed()
	for n, answer := range run.Answers {
		printed, err := b.store.TurnPrinted(t.Context(), got.ID, answer.Turn)
		if err != nil || !strings.Contains(string(printed), "verdict") {
			t.Errorf("turn %d of reviewer %d has %q (%v)", answer.Turn, n+1, printed, err)
		}
	}
	if got.Turns != run.Answers[2].Turn {
		t.Errorf("the task has had %d turns, and the last reviewer works in turn %d", got.Turns, run.Answers[2].Turn)
	}
}

// Without an answer nobody knows whether the work passes, so it waits for its person. Accepted
// again, it is reviewed again.
func TestLandingReview_NoAnswer(t *testing.T) {
	t.Parallel()
	b := ships(t, here, among(reviewers(reply{Stderr: "the account is gone", Exit: 1}, says(passes))), runner.NewRepo(t))
	b.atLanding(one)
	task := b.addWork("work.txt", "edit")
	got := b.land(task)
	wantStop(t, got, store.ProblemCheck, "The work could not be reviewed.")
	if outcomes(got) != "Review: impossible" || !strings.Contains(got.Landing.Stop.Detail, "The agent exited with code 1.") {
		t.Errorf("%s, %q", outcomes(got), got.Landing.Stop.Detail)
	}
	wantDone(t, b.land(task))
}

// A review counts as long as the work is the same. A person who accepts it although it has not
// passed has the last word.
func TestLandingReview_IsNotRepeated(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	disagrees := slices.Repeat([]reply{says("It is right as it is.")}, 3)
	b := ships(t, here, among(reviewers(slices.Repeat([]reply{says(fails)}, 4)...), rule{Replies: disagrees}), repo)
	b.atLanding(one)
	task := b.addWork("README.md", "edit")
	wantStop(t, b.land(task), store.ProblemCheck, "The work does not pass the review. The agent tried 3 times.")
	reviews := len(b.launches())
	wantDone(t, b.land(task))
	if n := len(b.launches()); n != reviews {
		t.Errorf("%d agents worked after the person had accepted the work", n-reviews)
	}

	b.follow(among(reviewers(says(passes))))
	task = b.addWork("README.md", "another")
	writeFile(t, filepath.Join(repo, "README.md"), "mine")
	wantStop(t, b.land(task), store.ProblemInTheWay, "README.md")
	git(t, repo, "checkout", "README.md")
	wantDone(t, b.land(task))
}

// review has the work of a task that waits reviewed, as its person does.
func (b *bench) review(task *store.Task, method hooks.Method) *store.Task {
	b.t.Helper()
	if err := b.store.CheckAgain(b.t.Context(), task.ID); err != nil {
		b.t.Fatal(err)
	}
	b.ReviewBackground(task.ID, method)
	b.settle()
	return b.task(task)
}

// A person can have work reviewed before they accept it, by another method than the one of the
// workspace. That counts at the landing.
func TestReview_ByHand(t *testing.T) {
	t.Parallel()
	b := ships(t, here, among(rule{Match: "--output-last-message", Replies: []reply{codexSays(passes), codexSays(passes)}}, reviewers(says(fails), says(passes)),
		rule{Replies: []reply{edits("quoted", "quoted.txt", "yes")}}), runner.NewRepo(t))
	task := b.addWork("work.txt", "edit")

	got := b.review(task, hooks.OneReviewer)
	if told := b.told(1); !strings.Contains(told, "A review has found this:\n\n- work.txt:1: The name is cut at a comma.") {
		t.Errorf("the agent is told %q", told)
	}
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "quoted" {
		t.Errorf("the task is %s with the answer %q", got.Status, text(got.Result))
	}
	if run, held := got.NotPassed(); held {
		t.Errorf("work that has changed is held by %+v", run)
	}

	got = b.review(task, hooks.Consensus)
	if run, _ := got.Reviewed(); outcomes(got) != "Review: passed" || run.Method != hooks.Consensus || len(run.Answers) != 3 {
		t.Errorf("the runs are %+v", got.Hooks)
	}
	b.atLanding(one)
	wantDone(t, b.land(task))
}

// What reviewers do at the same time can be told apart while they work: every step comes after the
// number of the turn that it is of.
func TestReview_StepsOfSeveralAtOnce(t *testing.T) {
	t.Parallel()
	reads := func(session string) reply {
		looks := strings.ReplaceAll(started+asked, `"s1"`, strconv.Quote(session))
		return held(reply{Stdout: strings.ReplaceAll(looks, "Let me look.", session+" looks.") + says(passes).Stdout})
	}
	b := ships(t, here, among(reviewers(reads("one"), reads("two"), reads("three"))), runner.NewRepo(t))
	b.atLanding(hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"opus", "sonnet", "haiku"}})
	task := b.addWork("work.txt", "edit")
	if err := b.store.CheckAgain(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.ReviewBackground(task.ID, hooks.Consensus)
	runner.WaitUntil(t, "the reviewers work", func() bool { return len(b.running()) == 3 && b.TaskEventsReader(task.ID) != nil })

	turnOf := map[string]int{}
	events, seen := b.TaskEventsReader(task.ID), []byte(nil)
	for len(turnOf) < 3 {
		chunk, err := events.ReadChunk(t.Context())
		if err != nil {
			t.Fatalf("after %q: %v", seen, err)
		}
		seen = append(seen, chunk...)
		turn, began := 0, map[string]int{}
		for e := range harness.ReadEvents(seen) {
			switch e.Kind {
			case harness.KindTurn:
				turn = e.Turn
			case harness.KindSystemInit:
				began[e.SessionID] = turn
			case harness.KindAssistantText:
				turnOf[strings.TrimSuffix(e.Text, " looks.")] = turn
			}
		}
		for session, turn := range turnOf {
			if began[session] != turn {
				t.Fatalf("the reviewer %s began in turn %d and goes on in %d", session, began[session], turn)
			}
		}
	}
	if turns := slices.Sorted(maps.Values(turnOf)); !slices.Equal(turns, []int{1, 2, 3}) {
		t.Errorf("the reviewers are in the turns %v", turns)
	}
	b.release()
	b.settle()
}

// The automation has no last word: work that a review has not passed is reviewed again before it
// lands without a person, also when the agent has had a turn since.
func TestLandingReview_NotByTheAutomation(t *testing.T) {
	t.Parallel()
	b := ships(t, here, among(reviewers(append(slices.Repeat([]reply{says(fails)}, 4), says(passes))...),
		rule{Replies: slices.Repeat([]reply{says("It is right as it is.")}, 4)}), runner.NewRepo(t))
	b.atLanding(one)
	task := b.addWork("work.txt", "edit")
	wantStop(t, b.land(task), store.ProblemCheck, "The work does not pass the review. The agent tried 3 times.")
	b.tell(task, "Are you sure?")
	got := b.acceptAs(task, store.Acceptance{By: store.TriggerAutoSubmit})
	wantDone(t, got)
	if outcomes(got) != "Review: passed" {
		t.Errorf("the work has landed with %q", outcomes(got))
	}
}

// What changes in work that is in a pull request already is looked at there, and by a review only
// when a person accepts it anew.
func TestLandingReview_InAPullRequest(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b, _ := onHost(t, pull, among(reviewers(says(passes), says(passes)), rule{Replies: []reply{edits("changed", "new.txt", "new")}}), repo)
	b.atLanding(one)
	task := b.land(b.addWork("work.txt", "work"))
	wantOnHost(t, task, repo, 1)
	first, _ := task.Reviewed()

	got := b.tell(task, "a reviewer wants more")
	wantOnHost(t, got, repo, 1)
	if last, _ := got.Reviewed(); last.ID != first.ID || got.Pulls[repo].Head == task.Pulls[repo].Head {
		t.Errorf("after a turn the last review is %+v, and the pull request is at %s", last, got.Pulls[repo].Head)
	}
	if last, _ := b.land(task).Reviewed(); last.ID == first.ID || last.Outcome != hooks.Passed {
		t.Errorf("accepted anew, the last review is %+v", last)
	}
}

// A review by hand goes by what is set for its method.
func TestReview_ByHandAsItIsSet(t *testing.T) {
	t.Parallel()
	b := ships(t, here, among(reviewers(slices.Repeat([]reply{says(passes)}, 3)...)), runner.NewRepo(t))
	b.atLanding(hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"opus", "sonnet"}})
	task := b.addWork("work.txt", "edit")
	if n := len(votes(t, b.review(task, hooks.Consensus))); n != 2 {
		t.Errorf("%d agents have reviewed the work, want the two that are set", n)
	}
	if n := len(votes(t, b.review(task, hooks.OneReviewer))); n != 1 {
		t.Errorf("%d agents have reviewed the work by one reviewer", n)
	}
}

// Work waits when nobody knows whether it passes, and says so.
func TestReview_ByHandWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	hangs := reply{Hold: true}
	b := ships(t, here, among(reviewers(reply{Stderr: "the account is gone", Exit: 1}, hangs)), runner.NewRepo(t))
	task := b.addWork("work.txt", "edit")
	got := b.review(task, hooks.OneReviewer)
	if run, held := got.NotPassed(); got.Status != store.TaskStatusWaiting || !held || run.Outcome != hooks.Impossible {
		t.Errorf("the task is %s, and %+v holds it", got.Status, run)
	}

	if err := b.store.CheckAgain(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.ReviewBackground(task.ID, hooks.OneReviewer)
	runner.WaitUntil(t, "the reviewer looks", func() bool { return len(b.taskLaunches()) == 2 })
	if err := b.store.StopTurn(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.StopAgents(task.ID)
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || outcomes(got) != "Review: stopped" {
		t.Errorf("stopped by its person the task is %s with %s", got.Status, outcomes(got))
	}
}

// A review that ran when the server stopped begins again.
func TestReview_AfterARestart(t *testing.T) {
	t.Parallel()
	dir := shipsFrom(t, here, runner.NewRepo(t))
	b := serverIn(t, dir, among(reviewers(held(says(passes)))))
	task := b.addWork("work.txt", "edit")
	if err := b.store.CheckAgain(t.Context(), task.ID); err != nil {
		t.Fatal(err)
	}
	b.ReviewBackground(task.ID, hooks.OneReviewer)
	runner.WaitUntil(t, "the reviewer looks", func() bool { return len(b.taskLaunches()) == 1 })
	b.Shutdown()
	b.store.Close()

	next := serverIn(t, dir, among(reviewers(says(passes))))
	next.RecoverOrphanedTasks(t.Context(), next.store)
	go next.KeepHooks(t.Context())
	runner.WaitUntil(t, "the task waits", func() bool { return next.task(task).Status == store.TaskStatusWaiting })
	next.settle()
	if got := next.task(task); outcomes(got) != "Review: passed" {
		t.Errorf("the runs are %s", outcomes(got))
	}
}

// Work that is put on commits of others is not reviewed again. The run says how many of them its
// reviewers have not seen, once the work is there: by a sync, by the landing, or by both.
func TestLandingReview_IsOlderThanWhatCameIn(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	b := ships(t, here, among(reviewers(says(passes))), repo)
	b.atLanding(one)
	task := b.addWork("README.md", "edit")
	since := func() int {
		t.Helper()
		run, ran := b.task(task).Reviewed()
		if !ran {
			t.Fatal("nobody has reviewed the work")
		}
		return run.Since
	}
	writeFile(t, filepath.Join(repo, "README.md"), "mine")
	wantStop(t, b.land(task), store.ProblemInTheWay, "README.md")
	if since() != 0 {
		t.Errorf("%d commits since the review, before any was made", since())
	}

	git(t, repo, "checkout", "README.md")
	commit(t, repo, "b.txt", "of others")
	commit(t, repo, "c.txt", "of others")
	if err := b.store.UpdateTaskStatus(t.Context(), task.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	b.SyncWorktrees(task.ID, store.TaskStatusWaiting)
	if since() != 2 {
		t.Errorf("after the sync: %d commits since the review, want 2", since())
	}
	commit(t, repo, "d.txt", "of others")
	wantDone(t, b.land(task))
	if since() != 3 {
		t.Errorf("after the landing: %d commits since the review, want 3", since())
	}
}

// A reviewer gets the task, each thing that has to be true and how the change is seen, and
// cannot change files.
func TestLandingReview_WhatAReviewerKnows(t *testing.T) {
	t.Parallel()
	b := ships(t, here, among(reviewers(says(passes))), runner.NewRepo(t))
	b.atLanding(one)
	task := b.addWork("work.txt", "edit")
	if err := b.store.KeepEvidence(t.Context(), task.ID, []evidence.Entry{{Says: "Names keep their commas", By: evidence.None}}, nil); err != nil {
		t.Fatal(err)
	}
	wantDone(t, b.land(task))
	told := b.told(0)
	for _, want := range []string{task.Prompt, "1. Names keep their commas", "diff --stat"} {
		if !strings.Contains(told, want) {
			t.Errorf("the reviewer is not told %q:\n%s", want, told)
		}
	}
	if args := b.taskLaunches()[0].Args; !slices.Contains(args, "--disallowedTools") {
		t.Errorf("the reviewer may change files: %q", args[:len(args)-1])
	}
}

// The files that came with a task are a part of what was asked for.
func TestLandingReview_FilesOfTheTask(t *testing.T) {
	t.Parallel()
	b := ships(t, here, among(reviewers(says(passes))), runner.NewRepo(t))
	b.atLanding(one)
	waiting := attachment.WaitingIn(t.TempDir())
	kept, err := waiting.Keep("plan.txt", strings.NewReader("three columns"))
	if err != nil {
		t.Fatal(err)
	}
	file, err := waiting.Find(kept.ID)
	if err != nil {
		t.Fatal(err)
	}
	task, wt := b.withWorktrees(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Files: []attachment.Source{file}}), store.TaskStatusWaiting)
	commit(t, wt, "work.txt", "work")
	wantDone(t, b.land(task))
	if told := b.told(0); !strings.Contains(told, "These files came with this message.") || !strings.Contains(told, "plan.txt") {
		t.Errorf("the reviewer is not told of the file:\n%s", told)
	}
}

// A person who has written what a reviewer is told has that told to each of them.
func TestLandingReview_InTheWordsOfThePerson(t *testing.T) {
	t.Parallel()
	own := t.TempDir()
	writeFile(t, filepath.Join(own, "review.tmpl"), "Our own words about {{.Task}}")
	b := serverIn(t, shipsFrom(t, here, runner.NewRepo(t)), among(rule{Match: "Our own words about", Replies: []reply{says(passes)}}),
		func(c *runner.RunnerConfig) { c.Prompts = prompts.NewManager(own) })
	b.atLanding(one)
	wantDone(t, b.land(b.addWork("work.txt", "edit")))
}

// A debate is a review like any other: it is asked for before the merge, its faults go to the agent
// of the task, and what the agent does about them is talked about again. The agent answers in a copy
// of its session, in which it changes nothing. However much a reviewer uses, the debate goes on.
func TestLandingReview_ADebate(t *testing.T) {
	t.Parallel()
	if !adversarial.Supported {
		t.Skip("the engine does not run on this system")
	}
	const nothing = "# Critic 1 - round 1 attacks\n\naspect: functional-logic\n"
	fault := says(nothing + "\n## c1-1 [work.txt:1]\n\nclaim: the name is cut at a comma\n\nexpected violation: a, b becomes a\n\nreproduction:\n```\nread it\n```\n")
	fault.Stdout = strings.Replace(fault.Stdout, `"input_tokens":7`, `"input_tokens":9000000`, 1)
	repo := runner.NewRepo(t)
	b := ships(t, here, among(
		rule{Match: "The change is not repeated in this message.", Replies: []reply{fault, says(nothing), says(nothing)}},
		rule{Match: "A reviewer has read the work", Replies: []reply{says("agree c1-1: the name needs quotes")}},
		rule{Match: "A review has found this", Replies: []reply{edits("quoted", "quoted.txt", "yes")}},
		rule{Replies: []reply{edits("done", "work.txt", "a, b")}},
	), repo)
	task := b.run(b.begin())
	b.atLanding(hooks.Hook{Review: hooks.Debate})
	b.accept(task)
	b.settle()

	got := b.task(task)
	wantDone(t, got)
	if run, _ := got.Reviewed(); outcomes(got) != "Review: passed" || run.Method != hooks.Debate || run.Problems != 0 {
		t.Errorf("the runs are %+v", got.Hooks)
	}
	if !exists(filepath.Join(repo, "quoted.txt")) {
		t.Error("what the agent has put right has not landed")
	}
	var defended, heard bool
	for _, l := range b.taskLaunches() {
		prompt := strings.Join(l.Args, " ") + l.Input
		if strings.Contains(prompt, "The change is not repeated in this message.") && (!strings.Contains(prompt, "diff --stat ") || strings.Contains(prompt, "+a, b")) {
			t.Errorf("a reviewer is told\n%s\nwant how it sees the change, and not the change", prompt)
		}
		if strings.Contains(prompt, "A reviewer has read the work that you have done in this session.") {
			defended = slices.Contains(l.Args, "--fork-session") && slices.Contains(l.Args, "--disallowedTools") && strings.Contains(prompt, "the name is cut at a comma")
		}
		if strings.Contains(prompt, "A review has found this") {
			heard = strings.Contains(prompt, "- work.txt:1: The name is cut at a comma.") && !slices.Contains(l.Args, "--fork-session")
		}
	}
	if !defended || !heard {
		t.Errorf("the agent has answered in a copy of its session: %t, and heard of the fault in its own: %t", defended, heard)
	}
	if spent := got.UsageBreakdown[store.SandboxActivityReview].CostUSD; spent != 2 {
		t.Errorf("four answers in two debates cost %v", spent)
	}
}

// Of several reviewers without a model each is on another account than the one before, as far as
// there are some, and the first on one that has not done the work.
func TestLandingReview_WhoReviews(t *testing.T) {
	t.Parallel()
	three := hooks.Hook{Review: hooks.Consensus}
	for name, tc := range map[string]struct {
		set      hooks.Hook
		settings []string
		want     string
	}{
		"one":                     {set: one, want: "claude"},
		"one with a model":        {set: hooks.Hook{Review: hooks.OneReviewer, Reviewers: []string{"opus"}}, settings: []string{"WALLFACER_REVIEW_MODEL=openai"}, want: "claude opus"},
		"a model for reviews":     {set: one, settings: []string{"WALLFACER_REVIEW_MODEL=openai"}, want: "codex"},
		"three":                   {set: three, want: "claude, codex, codex"},
		"three on a model of one": {set: three, settings: []string{"WALLFACER_REVIEW_MODEL=gpt-5"}, want: "claude, codex, codex gpt-5"},
		"two of them are chosen":  {set: hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"openai", "", "openai"}}, want: "claude, codex, codex"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := serverIn(t, shipsFrom(t, here, runner.NewRepo(t)), among(rule{Match: "--output-last-message", Replies: slices.Repeat([]reply{codexSays(passes)}, 3)}, reviewers(says(passes), says(passes))), withEnv(t, tc.settings...))
			b.atLanding(tc.set)
			wantDone(t, b.land(b.addWork("work.txt", "edit")))
			on := strings.Split(b.ranOn(), ", ")
			slices.Sort(on)
			if got := strings.Join(on, ", "); got != tc.want {
				t.Errorf("the reviewers ran on %q, want %q", got, tc.want)
			}
		})
	}
}

// A rule of the organization has work reviewed, also where the workspace does not or the
// repository has an exception. The person can land one task without.
func TestLandingReview_ByARule(t *testing.T) {
	t.Parallel()
	team := joins(t)
	team.says(rules.Rules{Review: rules.ByAgent})
	repo, _ := ofAcme(t, "tally")
	b := serverIn(t, shipsFrom(t, push, repo), among(reviewers(says(passes), says(passes))), team.serve)
	got := b.land(b.addWork("work.txt", "edit"))
	wantDone(t, got)
	if outcomes(got) != "Review: passed" {
		t.Errorf("without a hook the runs are %q", outcomes(got))
	}
	b.set(func(w *workspace.Workspace) {
		w.Hooks = hooks.Hooks{hooks.Landing: {{Review: hooks.Consensus, Reviewers: []string{"opus"}}}}
		w.HooksOf = map[string]hooks.Hooks{repo: {hooks.Landing: {}}}
	})
	got = b.land(b.addWork("more.txt", "edit"))
	wantDone(t, got)
	if run, ran := got.Reviewed(); !ran || run.Method != hooks.Consensus {
		t.Errorf("with an exception for the repository the runs are %+v", got.Hooks)
	}

	b.atLanding(one)
	task := b.addWork("urgent.txt", "edit")
	if err := b.store.AddException(t.Context(), task.ID, rules.Exception{Rule: rules.RuleReview, What: "not reviewed by agents", Reason: "the site is down"}); err != nil {
		t.Fatal(err)
	}
	if got = b.land(task); len(got.Hooks) != 0 {
		t.Errorf("with an exception for the task the runs are %+v", got.Hooks)
	}
	wantDone(t, got)
}
