// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv"
)

// taskDir is the folder of a task that its agent finds the others in.
func (b *bench) taskDir(task *store.Task) string {
	return filepath.Join(b.cfg.WorktreesDir, task.ID.String(), ".task")
}

func shortID(task *store.Task) string { return task.ID.String()[:8] }

// among answers the agents that summarize and name commits, and adds the other
// rules.
func among(rules ...rule) []rule {
	return append([]rule{
		{Match: oversightPrompt, Replies: slices.Repeat([]reply{oversightReply}, 20)},
		{Match: commitPrompt, Replies: slices.Repeat([]reply{says("find things")}, 20)},
	}, rules...)
}

// writes is a run that ends with text and leaves a letter in the outbox.
func writes(text, letter string) reply {
	rep := says(text)
	rep.Files = map[string]string{"$WALLFACER_TASK_DIR/outbox/question.md": letter}
	return rep
}

// carry starts the tasks that a person or another task has written to, and the parts that can
// begin, as the board does, until none is left.
func (b *bench) carry() {
	b.t.Helper()
	for woke := true; woke; {
		woke = false
		if err := b.store.SettleLetters(context.Background()); err != nil {
			b.t.Fatal(err)
		}
		for _, part := range b.store.ReadyParts(context.Background()) {
			if err := b.store.UpdateTaskStatus(context.Background(), part.ID, store.TaskStatusInProgress); err != nil {
				b.t.Fatal(err)
			}
			woke = true
			b.RunBackground(part.ID)
		}
		for _, task := range b.store.ListWork(context.Background(), store.TaskStatusWaiting, store.TaskStatusFailed) {
			goesOn, err := b.store.Wake(context.Background(), task.ID, func(t *store.Task) bool { return t.HasNews() || t.IsAsked(5) })
			if err != nil {
				b.t.Fatal(err)
			}
			if goesOn {
				woke = true
				b.RunBackground(task.ID)
			}
		}
		b.settle()
	}
}

// launchedWith returns the command lines that contain a phrase.
func (b *bench) launchedWith(phrase string) (lines []string) {
	b.t.Helper()
	for _, l := range b.taskLaunches() {
		if line := strings.Join(l.Args, " "); strings.Contains(line, phrase) {
			lines = append(lines, line)
		}
	}
	return lines
}

// TestEdge_QuestionAndAnswer checks two tasks that talk: one asks and waits, the
// other one answers with the last text of a turn that is no part of its work, and
// the answer starts the next turn of the first. It does not matter whether the
// harness goes on with a session.
func TestEdge_QuestionAndAnswer(t *testing.T) {
	t.Parallel()
	for id, end := range map[harness.ID]func(string) reply{harness.Claude: says, harness.Codex: codexSays} {
		t.Run(string(id), func(t *testing.T) {
			t.Parallel()
			b := newBench(t, []string{runner.NewRepo(t)}, nil, withEnv(t, "WALLFACER_SMALL_MODEL=claude"))
			opts := store.TaskCreateOptions{Prompt: "rename Get", Sandbox: id, SandboxByActivity: map[store.SandboxActivity]harness.ID{store.SandboxActivityOversight: harness.Claude}}
			other := b.addTask(store.TaskStatusInProgress, opts)
			renamed := end("renamed it")
			renamed.Files = map[string]string{"work.txt": "renamed"}
			b.follow(among(rule{Match: "", Replies: []reply{renamed}}))
			b.run(other)

			opts.Prompt = "call Find"
			asking := b.addTask(store.TaskStatusInProgress, opts)
			question := end("I have asked")
			question.Files = map[string]string{"$WALLFACER_TASK_DIR/outbox/question.md": "to: " + shortID(other) + "\nasks: yes\n\nIs it Find now?"}
			b.follow(among(
				rule{Match: "in answer to your question", Replies: []reply{end("called it")}},
				rule{Match: "Is it Find now?", Replies: []reply{end("Yes, since the last commit.")}},
				rule{Match: "call Find", Replies: []reply{question}},
			))
			got := b.run(asking)
			if got.Status != store.TaskStatusWaiting || len(got.Asked) != 1 || got.Asked[0].Task != other.ID {
				t.Fatalf("status %s with the open questions %+v, want the task to wait for the answer", got.Status, got.Asked)
			}

			b.carry()
			got, answered := b.task(asking), b.task(other)
			if got.Status != store.TaskStatusWaiting || text(got.Result) != "called it" || len(got.Asked) != 0 || got.Turns != 2 {
				t.Errorf("status %s, result %q after %d turns, open questions %+v", got.Status, text(got.Result), got.Turns, got.Asked)
			}
			if told := b.launchedWith("in answer to your question"); len(told) != 1 || !strings.Contains(told[0], "Yes, since the last commit.") || !strings.Contains(told[0], shortID(other)) {
				t.Errorf("the task that asked was told %q", told)
			}
			if asked := b.launchedWith("Is it Find now?"); len(asked) == 0 || !strings.Contains(asked[0], shortID(asking)) || !strings.Contains(asked[0], "waits for your answer") {
				t.Errorf("the other task was told %q", asked)
			}
			if text(answered.Result) != "renamed it" || answered.Turns != 2 || answered.Status != store.TaskStatusWaiting {
				t.Errorf("status %s, result %q after %d turns, want what it was before the question", answered.Status, text(answered.Result), answered.Turns)
			}
			first := b.launchedWith("call Find")[0]
			if !strings.Contains(first, "outbox/") || !strings.Contains(first, b.taskDir(asking)) {
				t.Errorf("the first prompt was %q, want how to write to the others", first)
			}
			if id == harness.Codex && !strings.Contains(first, "--add-dir "+b.taskDir(asking)) {
				t.Errorf("codex was started with %q, want the folder of the task to be writable", first)
			}
		})
	}
}

// again puts a task that waits back into progress.
func (b *bench) again(task *store.Task) (id [16]byte) {
	b.t.Helper()
	if err := b.store.UpdateTaskStatus(context.Background(), task.ID, store.TaskStatusInProgress); err != nil {
		b.t.Fatal(err)
	}
	return task.ID
}

// TestEdge_AnAnswerThatChangesFiles checks a turn about a question that changes the
// work: nobody has read that yet.
func TestEdge_AnAnswerThatChangesFiles(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	other := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "rename Get"})
	asking := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "call Find"})
	fixes := says("No, but it is now.")
	fixes.Files = map[string]string{"find.go": "package store"}
	b.follow(among(
		rule{Match: "Is it Find now?", Replies: []reply{fixes}},
		rule{Match: "in answer to your question", Replies: []reply{says("called it")}},
		rule{Match: "call Find", Replies: []reply{writes("I have asked", "to: "+shortID(other)+"\nasks: yes\n\nIs it Find now?")}},
		rule{Match: "rename Get", Replies: []reply{says("renamed it")}},
	))
	b.run(other)
	if err := b.store.UpdateTaskStatus(t.Context(), asking.ID, store.TaskStatusInProgress); err != nil {
		t.Fatal(err)
	}
	b.run(asking)
	b.carry()
	if got := b.task(other); text(got.Result) != "No, but it is now." {
		t.Errorf("result %q, want the new answer", text(got.Result))
	}
}

// TestEdge_LettersAtTheEndOfAnAnswer checks an agent that cannot write into the
// folder: what stands at the end of its answer is sent in the same way.
func TestEdge_LettersAtTheEndOfAnAnswer(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "rename Get"})
	b.follow(among(rule{Match: "", Replies: []reply{
		says("Done.\n\n--- message\nto: " + shortID(other) + "\n\nGet is gone.\n--- message\nto: nobody\n\nHello"), says("I see"),
	}}))
	got := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Get"}))
	if inbox := b.task(other).Inbox; len(inbox) != 1 || inbox[0].Text != "Get is gone." || inbox[0].From.Task != got.ID || inbox[0].Asks {
		t.Errorf("the other task has %+v", inbox)
	}
	if second := b.told(1); !strings.Contains(second, "message 2 of your answer") || !strings.Contains(second, `"nobody"`) {
		t.Errorf("the agent was told %q, want what was not sent", second)
	}
	if got.Status != store.TaskStatusWaiting || !strings.HasPrefix(text(got.Result), "Done.") {
		t.Errorf("status %s, result %q, want the answer to the work", got.Status, text(got.Result))
	}
}

// TestEdge_LettersThatAreNotSent checks that an agent hears why.
func TestEdge_LettersThatAreNotSent(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "rename Get"})
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Get"})
	to := "to: " + shortID(other) + "\n\n"
	work := says("done")
	work.Files = map[string]string{
		"$WALLFACER_TASK_DIR/outbox/1.md":    "Hello?",
		"$WALLFACER_TASK_DIR/outbox/2.md":    to,
		"$WALLFACER_TASK_DIR/outbox/3.md":    "to: " + shortID(task) + "\n\nTo myself",
		"$WALLFACER_TASK_DIR/outbox/4.md":    to + strings.Repeat("long ", 4000),
		"$WALLFACER_TASK_DIR/outbox/.5.md":   to + "of an editor",
		"$WALLFACER_TASK_DIR/outbox/six.txt": "TO : `" + strings.ToUpper(shortID(other)) + "`\r\nAsks: no\r\nwithout the empty line",
	}
	b.follow(among(rule{Match: "", Replies: []reply{work, says("I see")}}))
	b.run(task)
	second := b.told(1)
	for _, want := range []string{`1.md: It does not begin with a line "to: "`, "2.md: It has no text", "3.md: The id is that of your own task", "4.md: It is longer than 16 KB"} {
		if !strings.Contains(second, want) {
			t.Errorf("the agent was told %q, want %q in it", second, want)
		}
	}
	if inbox := b.task(other).Inbox; len(inbox) != 1 || inbox[0].Text != "without the empty line" {
		t.Errorf("the other task has %+v", inbox)
	}
	if left, err := os.ReadDir(filepath.Join(b.taskDir(task), "outbox")); err != nil || len(left) != 1 {
		t.Errorf("the outbox holds %v, %v, want only the file of the editor", left, err)
	}
}

// TestEdge_TooManyLetters checks that an agent sends so many in one turn only.
func TestEdge_TooManyLetters(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "rename Get"})
	letters := strings.Repeat("--- message\nto: "+shortID(other)+"\n\nGet is gone.\n", 22)
	b.follow(among(rule{Match: "", Replies: []reply{says("Done.\n" + letters), says("I see")}}))
	b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Get"}))
	if inbox := b.task(other).Inbox; len(inbox) != 20 {
		t.Errorf("the other task has %d messages, want 20", len(inbox))
	}
	if second := b.told(1); !strings.Contains(second, "You have sent 20 messages in this turn") {
		t.Errorf("the agent was told %q", second)
	}
}

// TestEdge_TheFolderDuringATurn checks what an agent sees while it works: the
// files of the others, what is said to it, and that its letters are gone at once.
func TestEdge_TheFolderDuringATurn(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{held(says("done")), says("read")}}))
	other, worktree := b.addWorktreeTask(store.TaskStatusWaiting)
	writeFile(t, filepath.Join(worktree, "store.go"), "package store")
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Get"})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.taskLaunches()) == 1 })
	dir := b.taskDir(task)
	board := func() map[string]runner.BoardTask {
		var m runner.BoardManifest
		runner.WaitUntil(t, "the board can be read", func() bool { // on Windows not while it is written
			return json.Unmarshal([]byte(readFile(filepath.Join(dir, "board.json"))), &m, jsonopt.Read) == nil
		})
		tasks := map[string]runner.BoardTask{}
		for _, on := range m.Tasks {
			tasks[on.ID] = on
		}
		return tasks
	}
	if got := board()[other.ID.String()]; got.Status != store.TaskStatusWaiting || !slices.Equal(got.Files, []string{"store.go"}) {
		t.Errorf("the board has %+v, want the state and the file of the other task", got)
	}

	writeFile(t, filepath.Join(dir, "outbox", "note.md"), "to: "+shortID(other)+"\n\nGet is gone.")
	runner.WaitUntil(t, "the letter is sent", func() bool { return len(b.task(other).Inbox) == 1 })
	b.accept(other)
	runner.WaitUntil(t, "the board shows the merge", func() bool { return len(board()[other.ID.String()].Merged) == 1 })

	b.say(task, "mind the docs")
	unread, err := b.store.Post(t.Context(), task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "and the tests"})
	if err != nil {
		t.Fatal(err)
	}
	inbox := func() string {
		var all []string
		files, _ := filepath.Glob(filepath.Join(dir, "inbox", "*.md"))
		for _, file := range files {
			all = append(all, readFile(file))
		}
		return strings.Join(all, "\n")
	}
	runner.WaitUntil(t, "the messages are files", func() bool {
		return strings.Contains(inbox(), "mind the docs") && strings.Contains(inbox(), "and the tests")
	})
	if _, err := b.store.TakeBack(t.Context(), task.ID, unread.Message.ID); err != nil {
		t.Fatal(err)
	}
	runner.WaitUntil(t, "what was taken back is gone", func() bool {
		return strings.Contains(inbox(), "mind the docs") && !strings.Contains(inbox(), "and the tests")
	})
	b.release()
	b.settle()
	if got := b.task(task); got.Status != store.TaskStatusWaiting || text(got.Result) != "read" {
		t.Errorf("status %s, result %q", got.Status, text(got.Result))
	}
}

// TestEdge_ALetterThatCannotGoYet checks that the file of a message that was taken back
// goes later when something is in the way at first. A folder with a file in it stands for
// what is open on Windows.
func TestEdge_ALetterThatCannotGoYet(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{held(says("done"))}}))
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Get"})
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.taskLaunches()) == 1 })
	sent, err := b.store.Post(t.Context(), task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "and the tests"})
	if err != nil {
		t.Fatal(err)
	}
	letters := filepath.Join(b.taskDir(task), "inbox", "*.md")
	var letter string
	runner.WaitUntil(t, "the message is a file", func() bool {
		files, _ := filepath.Glob(letters)
		if len(files) == 1 {
			letter = files[0]
		}
		return letter != ""
	})
	if err := errors.Join(os.Remove(letter), os.Mkdir(letter, 0o755)); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(letter, "in the way"), "")
	if _, err := b.store.TakeBack(t.Context(), task.ID, sent.Message.ID); err != nil {
		t.Fatal(err)
	}
	// The second of these is written after the server has tried to remove the first letter.
	for _, text := range []string{"and the docs", "and the changelog"} {
		later, err := b.store.Post(t.Context(), task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: text})
		if err != nil {
			t.Fatal(err)
		}
		runner.WaitUntil(t, "the next message is a file", func() bool {
			files, _ := filepath.Glob(strings.Replace(letters, "*", "*"+later.Message.ID.String()[:8]+"*", 1))
			return len(files) == 1
		})
	}
	if err := os.Remove(filepath.Join(letter, "in the way")); err != nil {
		t.Fatal(err)
	}
	runner.WaitUntil(t, "the message that was taken back is gone", func() bool {
		_, err := os.Stat(letter)
		return errors.Is(err, fs.ErrNotExist)
	})
	b.release()
	b.settle()
}

// TestEdge_TwoTasksChangeOneFile checks that both of them hear of it, also in two projects, with
// what they are told next: it is not worth a turn of its own.
func TestEdge_TwoTasksChangeOneFile(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(
		rule{Match: "also changes store.go.", Replies: []reply{says("I keep it small"), says("I keep it small")}},
		rule{Match: "", Replies: []reply{held(showing("one", someEvidence, nil)), held(showing("two", someEvidence, nil))}},
	))
	one := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "rename Get"})
	two := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Set", Project: "other"})
	b.RunBackground(one.ID)
	b.RunBackground(two.ID)
	runner.WaitUntil(t, "both agents work", func() bool { return len(b.taskLaunches()) == 2 })
	for _, task := range []*store.Task{one, two} {
		for _, worktree := range b.task(task).WorktreePaths {
			writeFile(t, filepath.Join(worktree, "store.go"), "package store // "+task.Prompt)
			writeFile(t, filepath.Join(worktree, shortID(task)+".go"), "package store")
		}
	}
	b.release()
	b.settle()
	for task, other := range map[*store.Task]*store.Task{one: two, two: one} {
		if got := b.task(task); got.Status != store.TaskStatusWaiting || got.Turns != 1 {
			t.Errorf("%s is %s after %d turns, want it to wait after its work", task.Prompt, got.Status, got.Turns)
		}
		got := b.tell(b.task(task), "a comment more")
		told := b.events(task, store.EventTypeMessage)
		if strings.Count(told, "also changes store.go.") != 1 || !strings.Contains(told, shortID(other)) || text(got.Result) != "I keep it small" {
			t.Errorf("%s was told %q and answers %q, want the one file that both change", task.Prompt, told, text(got.Result))
		}
	}
}

// TestEdge_ALetterThatCannotBeRemoved checks that a letter whose file stays is sent once, and that
// the agent hears once of one that cannot be sent. The outbox is looked at several times in a turn.
func TestEdge_ALetterThatCannotBeRemoved(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{says("first"), says("second"), says("third"), says("fourth")}}))
	other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "rename Get"})
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Get"}))
	outbox := filepath.Join(b.taskDir(task), "outbox")
	writeFile(t, filepath.Join(outbox, "gone.md"), "to: "+shortID(other)+"\n\nGet is gone.")
	writeFile(t, filepath.Join(outbox, "notes.txt"), "nothing for anybody")
	testenv.MakeReadOnly(t, outbox)
	b.tell(task, "go on")
	if sent := b.events(task, store.EventTypeLetter); strings.Count(sent, "Get is gone.") != 1 {
		t.Errorf("the history of the task has %q, want the message once", sent)
	}
	if inbox := b.task(other).Inbox; len(inbox) != 1 {
		t.Errorf("the other task has %+v", inbox)
	}
	if turns := len(b.taskLaunches()); turns != 3 || !strings.Contains(b.told(2), "- notes.txt: ") || len(b.task(task).Inbox) > 0 {
		t.Errorf("%d turns, and the agent still has to hear %+v, want one more turn that tells it once", turns, b.task(task).Inbox)
	}
}

// TestEdge_ALetterOutlivesTheServer checks a letter that lay in the outbox when the
// server was killed, and the questions that the agent had been given then: the
// letter answers one of them, and the other one waits for the next turn.
func TestEdge_ALetterOutlivesTheServer(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{says("done")}}))
	other := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "rename Get"})
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Get"})
	b.run(task)
	question := store.Message{Text: "Is it Find now?", Asks: true}
	question.ID[0] = 1
	if err := b.store.Send(t.Context(), other.ID, task.ID, question); err != nil {
		t.Fatal(err)
	}
	second := store.Message{Text: "And Set?", Asks: true}
	second.ID[0] = 2
	third := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "rename Set"})
	if err := b.store.Send(t.Context(), third.ID, task.ID, second); err != nil {
		t.Fatal(err)
	}
	b.again(task)
	if _, err := b.store.GiveMessages(t.Context(), task.ID, 2); err != nil {
		t.Fatal(err)
	}
	b.Shutdown()
	b.store.Close()
	writeFile(t, filepath.Join(b.taskDir(task), "outbox", "note.md"), "to: "+shortID(other)+"\n\nGet is gone.")

	for range 2 {
		again, err := storetest.NewFileStore(t, b.data)
		if err != nil {
			t.Fatal(err)
		}
		b.store = again
		b.Runner = runner.NewRunner(again, b.cfg)
		b.RecoverOrphanedTasks(context.Background(), again)
		inbox := b.task(other).Inbox
		if len(inbox) != 1 || inbox[0].Text != "Get is gone." || inbox[0].Answers != question.ID {
			t.Errorf("the other task has %+v, want the answer once", inbox)
		}
		if got := b.task(task); got.Status != store.TaskStatusWaiting || len(got.Inbox) != 1 || got.Inbox[0].ID != second.ID || !got.IsAsked(5) {
			t.Errorf("status %s with %+v, want only the second question to wait", got.Status, got.Inbox)
		}
		b.Shutdown()
		again.Close()
	}
}

// TestEdge_AWorkflowAnswers checks a task with several agents: what the first of them
// says is the answer, and any of them can ask.
func TestEdge_AWorkflowAnswers(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil, crewOf(t, inSequence))
	asking := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "call Find"})
	task := b.addCrewTask(store.TaskCreateOptions{Prompt: "rename Get"})
	question := store.Message{Text: "Is it Find now?", Asks: true}
	question.ID[0] = 1
	if err := b.store.Send(t.Context(), asking.ID, task.ID, question); err != nil {
		t.Fatal(err)
	}
	work := says("renamed it")
	work.Files = map[string]string{"$WALLFACER_TASK_DIR/outbox/note.md": "to: " + shortID(asking) + "\nasks: yes\n\nDo you call Get?"}
	b.follow(among(
		rule{Match: writer, Replies: []reply{says("It is Find.")}},
		rule{Match: checker, Replies: []reply{work}},
		rule{Match: thinker, Replies: []reply{says("all done")}},
	))
	got := b.run(task)
	if got.Status != store.TaskStatusWaiting || len(got.Inbox) != 0 || len(got.Asked) != 1 {
		t.Errorf("status %s, inbox %+v, open questions %+v", got.Status, got.Inbox, got.Asked)
	}
	inbox := b.task(asking).Inbox
	if len(inbox) != 2 || inbox[0].Text != "It is Find." || inbox[0].Answers != question.ID || inbox[1].Text != "Do you call Get?" || !inbox[1].Asks {
		t.Errorf("the task that asked has %+v, want the answer and a question", inbox)
	}
	for i, line := range b.launchedWith("I am the") {
		if strings.Contains(line, "Is it Find now?") != (i == 0) {
			t.Errorf("agent %d was told %q, want the question to be put to the first one", i+1, line)
		}
	}
}

// TestEdge_AStoppedTurnOwesTheAnswer checks a question whose turn a person has
// ended: the task that asked still waits, and the next turn is told it again.
func TestEdge_AStoppedTurnOwesTheAnswer(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, among(rule{Match: "", Replies: []reply{held(reply{Stdout: started}), says("It is Find.")}}))
	asking := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{Prompt: "call Find"})
	task := b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "rename Get"})
	question := store.Message{Text: "Is it Find now?", Asks: true}
	question.ID[0] = 1
	if err := b.store.Send(t.Context(), asking.ID, task.ID, question); err != nil {
		t.Fatal(err)
	}
	b.RunBackground(task.ID)
	runner.WaitUntil(t, "the agent works", func() bool { return len(b.taskLaunches()) == 1 })
	b.StopAgents(task.ID)
	runner.WaitUntil(t, "the task waits", func() bool { return b.task(task).Status == store.TaskStatusWaiting })
	b.settle()
	if got := b.task(asking).Inbox; len(got) != 0 {
		t.Errorf("the task that asked has %+v, want nothing yet", got)
	}

	b.release()
	b.tell(task, "go on")
	if second := b.told(1); !strings.Contains(second, "Is it Find now?") || !strings.Contains(second, "go on") {
		t.Errorf("the agent was told %q, want the question again", second)
	}
	if got := b.task(asking).Inbox; len(got) != 1 || got[0].Text != "It is Find." {
		t.Errorf("the task that asked has %+v, want the answer", got)
	}
}

// TestEdge_TheBoardOfSeveralFolders checks what is on the board about tasks whose
// work is in two folders, and the list of worktrees beside it.
func TestEdge_TheBoardOfSeveralFolders(t *testing.T) {
	t.Parallel()
	one, plain := runner.NewRepo(t), t.TempDir()
	writeFile(t, filepath.Join(plain, "README.md"), "start\n")
	seen := says("done")
	seen.Files = map[string]string{"${WALLFACER_SIBLING_WORKTREES_JSON}.seen": "", "${WALLFACER_BOARD_JSON}.seen": ""}
	b := newBench(t, []string{one, plain}, among(rule{Match: "", Replies: []reply{seen}}))
	other, worktree := b.addWorktreeTask(store.TaskStatusWaiting)
	for i := range 101 {
		writeFile(t, filepath.Join(worktree, "many", fmt.Sprintf("%03d.txt", i)), "x")
	}
	writeFile(t, filepath.Join(other.WorktreePaths[plain], "README.md"), "changed\n")
	next := b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{DependsOn: []string{other.ID.String()}})
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{MountWorktrees: true}))

	for _, name := range []string{"board.json.seen", "sibling_worktrees.json.seen"} {
		if !exists(filepath.Join(b.taskDir(task), name)) {
			t.Errorf("the agent was not told of %s", strings.TrimSuffix(name, ".seen"))
		}
	}
	if siblings := readFile(filepath.Join(b.taskDir(task), "sibling_worktrees.json")); !strings.Contains(siblings, shortID(other)) {
		t.Errorf("the list of worktrees is %s", siblings)
	}
	m, err := b.BoardOf(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, on := range m.Tasks {
		switch on.ID {
		case other.ID.String():
			if len(on.Files) != 100 || on.MoreFiles != 2 || !strings.Contains(strings.Join(on.Files, " "), "/") {
				t.Errorf("%d files and %d more: %v", len(on.Files), on.MoreFiles, on.Files)
			}
		case next.ID.String():
			if !slices.Equal(on.WaitsFor, []string{shortID(other)}) {
				t.Errorf("the task in the backlog waits for %v", on.WaitsFor)
			}
		}
	}
}

// TestEdge_AFinishedTaskGoesOn checks a message to a task whose work is merged: the
// same conversation goes on in a new worktree that begins at the target as it is
// now, whatever the person has checked out, and its work is merged as well.
func TestEdge_AFinishedTaskGoesOn(t *testing.T) {
	t.Parallel()
	repo := runner.NewRepo(t)
	first, second := says("made it"), says("documented it")
	first.Files, second.Files = map[string]string{"find.go": "package store"}, map[string]string{"find.md": "# Find"}
	b := newBench(t, []string{repo}, among(rule{Match: "", Replies: []reply{first, second}}))
	task := b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "find things"}))
	done := b.land(task)
	if done.Status != store.TaskStatusDone || len(done.Merges) != 1 {
		t.Fatalf("status %s, merges %+v: %s", done.Status, done.Merges, b.events(task, store.EventTypeError))
	}
	main := done.Targets[repo]
	git(t, repo, "commit", "--allow-empty", "-m", "of somebody else")
	git(t, repo, "checkout", "-q", "-b", "elsewhere", "HEAD~2")

	got := b.tell(task, "and the docs")
	told := b.launchedWith("and the docs")
	if got.Status != store.TaskStatusWaiting || text(got.Result) != "documented it" || len(told) != 1 || !strings.Contains(told[0], "--resume s1") {
		t.Fatalf("status %s, result %q, told %q: %s", got.Status, text(got.Result), told, b.events(task, store.EventTypeError))
	}
	worktree := got.WorktreePaths[repo]
	if worktree != done.WorktreePaths[repo] || readFile(filepath.Join(worktree, "find.go")) == "" {
		t.Errorf("the worktree is %q, want it at %q with the work so far", worktree, done.WorktreePaths[repo])
	}
	if git(t, worktree, "merge-base", "HEAD", main) != git(t, repo, "rev-parse", main) {
		t.Error("the new work does not begin at the target as it is now")
	}

	got = b.land(got)
	if got.Status != store.TaskStatusDone || len(got.Merges) != 2 || got.Merges[0].Commits[repo] == got.Merges[1].Commits[repo] {
		t.Fatalf("status %s, merges %+v: %s", got.Status, got.Merges, b.events(task, store.EventTypeError))
	}
	commits, err := runner.TaskCommits(t.Context(), computer.New(), b.store, task.ID)
	if err != nil || len(commits) != 2 {
		t.Errorf("%d commits on record (%v), want those of both landings", len(commits), err)
	}
	for _, file := range []string{"find.go", "find.md"} {
		if git(t, repo, "ls-tree", "--name-only", main, file) != file {
			t.Errorf("%s is not on %s", file, main)
		}
	}
	if git(t, repo, "branch", "--show-current") != "elsewhere" || git(t, repo, "branch", "--list", "task/*") != "" {
		t.Errorf("branches: %s", git(t, repo, "branch"))
	}
}

// TestEdge_AnIdThatFitsSeveralTasks is not sent to any of them. A message that asks nothing is,
// and says that it needs no answer.
func TestEdge_AnIdThatFitsSeveralTasks(t *testing.T) {
	t.Parallel()
	b := newBench(t, []string{runner.NewRepo(t)}, nil)
	var others []*store.Task
	for _, id := range []string{"aaaaaaaa-1111-4111-8111-111111111111", "aaaaaaaa-2222-4222-8222-222222222222"} {
		others = append(others, b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{ID: uuid.MustParse(id), Prompt: "rename Get"}))
	}
	b.follow(among(
		rule{Match: "remove Get", Replies: []reply{writes("done", "to: aaaaaaaa\n\nGet is gone.")}},
		rule{Match: "Several tasks have an id that begins with", Replies: []reply{writes("done", "to: aaaaaaaa-2222\n\nGet is gone.")}},
		rule{Match: "rename Get", Replies: []reply{says("I see")}},
	))
	b.run(b.addTask(store.TaskStatusInProgress, store.TaskCreateOptions{Prompt: "remove Get"}))
	if told := b.launchedWith("Several tasks have an id that begins with"); len(told) != 1 {
		t.Errorf("the agent was told %q", told)
	}
	if first, second := b.task(others[0]).Inbox, b.task(others[1]).Inbox; len(first) != 0 || len(second) != 1 {
		t.Fatalf("the first has %+v, and the second %+v", first, second)
	}
	b.again(others[1])
	b.run(others[1])
	if told := b.launchedWith("It needs no answer:"); len(told) != 1 || !strings.Contains(told[0], "Get is gone.") {
		t.Errorf("the other task was told %q", told)
	}
}
