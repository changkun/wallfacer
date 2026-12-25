// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

func fromPerson(text string) store.Message {
	return store.Message{From: store.Sender{Kind: store.FromPerson}, Text: text}
}

func fromWallfacer(about store.MessageTopic, text string) store.Message {
	return store.Message{From: store.Sender{Kind: store.FromWallfacer}, About: about, Text: text}
}

// mailbox is a store with one task.
type mailbox struct {
	*store.Store
	t   *testing.T
	dir string
	id  uuid.UUID
}

func newMailbox(t *testing.T, status store.TaskStatus) *mailbox {
	t.Helper()
	dir := t.TempDir()
	s, err := storetest.NewFileStore(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "count the signs", Timeout: 5})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ForceUpdateTaskStatus(t.Context(), task.ID, status); err != nil {
		t.Fatal(err)
	}
	return &mailbox{Store: s, t: t, dir: dir, id: task.ID}
}

// restart reads the store from its folder again, as the next start does.
func (b *mailbox) restart() {
	b.t.Helper()
	b.Close()
	s, err := storetest.NewFileStore(b.t, b.dir)
	if err != nil {
		b.t.Fatal(err)
	}
	b.Store = s
}

func (b *mailbox) task() *store.Task {
	b.t.Helper()
	task, err := b.GetTask(b.t.Context(), b.id)
	if err != nil {
		b.t.Fatal(err)
	}
	return task
}

func (b *mailbox) post(m store.Message) store.Posted {
	b.t.Helper()
	posted, err := b.Post(b.t.Context(), b.id, m)
	if err != nil {
		b.t.Fatal(err)
	}
	return posted
}

func texts(messages []store.Message) []string {
	out := []string{}
	for _, m := range messages {
		out = append(out, m.Text)
	}
	return out
}

func (b *mailbox) wantWaiting(want ...string) {
	b.t.Helper()
	if got := texts(b.task().WaitingMessages()); !slices.Equal(got, want) {
		b.t.Errorf("waiting messages = %q, want %q", got, want)
	}
}

// What a message does depends on the status of the task and on who says it.
func TestPost(t *testing.T) {
	person, wallfacer := fromPerson("use a map"), fromWallfacer(store.AboutConflict, "it does not fit")
	for _, tc := range []struct {
		status store.TaskStatus
		m      store.Message
		want   store.TaskStatus // empty: the message is refused
	}{
		{store.TaskStatusBacklog, person, store.TaskStatusBacklog},
		{store.TaskStatusInProgress, person, store.TaskStatusInProgress},
		{store.TaskStatusWaiting, person, store.TaskStatusInProgress},
		{store.TaskStatusCommitting, person, store.TaskStatusCommitting},
		{store.TaskStatusFailed, person, store.TaskStatusInProgress},
		{store.TaskStatusDone, person, store.TaskStatusInProgress},
		{store.TaskStatusCancelled, person, ""},

		{store.TaskStatusInProgress, wallfacer, store.TaskStatusInProgress},
		{store.TaskStatusWaiting, wallfacer, store.TaskStatusWaiting},
		{store.TaskStatusCommitting, wallfacer, store.TaskStatusCommitting},
		{store.TaskStatusFailed, wallfacer, store.TaskStatusFailed},
	} {
		t.Run(string(tc.status)+" "+string(tc.m.From.Kind), func(t *testing.T) {
			b := newMailbox(t, tc.status)
			posted, err := b.Post(t.Context(), b.id, tc.m)
			if tc.want == "" {
				if !errors.Is(err, store.ErrTaskClosed) {
					t.Fatalf("Post = %v, want ErrTaskClosed", err)
				}
				b.wantWaiting()
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := b.task().Status; got != tc.want {
				t.Errorf("status = %q, want %q", got, tc.want)
			}
			if want := tc.want != tc.status; posted.Starts != want {
				t.Errorf("Starts = %v, want %v", posted.Starts, want)
			}
			// It is stored, not only accepted.
			b.restart()
			b.wantWaiting(tc.m.Text)
		})
	}
}

// What was found out about the work says nothing about what the agent does next.
func TestPost_StartsWithoutTheOldVerdicts(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	if _, err := b.EndTest(t.Context(), b.id, "fail", "signs are not read"); err != nil {
		t.Fatal(err)
	}
	if err := b.UpdateTaskReview(t.Context(), b.id, 2, "it is slow", ""); err != nil {
		t.Fatal(err)
	}
	b.post(fromPerson("use a map"))
	task := b.task()
	if task.LastTestResult != "" || task.ReviewOutcome != "" || task.TestFailCount != 0 {
		t.Errorf("test %q, review %q, failed tests %d; want none of them", task.LastTestResult, task.ReviewOutcome, task.TestFailCount)
	}
	b.wantWaiting("signs are not read", "use a map")
}

// A limit that was raised no longer holds the task, and one that is still
// reached does.
func TestPost_ForgetsWhyTheTaskStopped(t *testing.T) {
	for limit, want := range map[float64]store.FailureCategory{9: "", 0.2: store.FailureCategoryBudget} {
		b := newMailbox(t, store.TaskStatusWaiting)
		for _, err := range []error{
			b.EditTask(t.Context(), b.id, store.TaskEdit{Limits: store.TaskLimits{MaxCostUSD: &limit}}),
			b.AccumulateSubAgentUsage(t.Context(), b.id, store.SandboxActivityImplementation, store.TaskUsage{CostUSD: 0.4}),
			b.SetTaskFailureCategory(t.Context(), b.id, store.FailureCategoryBudget),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
		b.post(fromPerson("go on"))
		if got := b.task().FailureCategory; got != want {
			t.Errorf("limit %v: FailureCategory = %q, want %q", limit, got, want)
		}
	}
}

// Of two conflicts only the last one is true. What people say all counts.
func TestPost_OneMessageAboutEachTopic(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	b.post(fromWallfacer(store.AboutConflict, "a.go does not fit"))
	b.post(fromPerson("use a map"))
	b.post(fromWallfacer(store.AboutConflict, "b.go does not fit"))
	b.post(fromPerson("and sort it"))
	b.wantWaiting("use a map", "b.go does not fit", "and sort it")
}

// A message that came during a turn starts the next one, whoever sent it.
func TestEndTurn(t *testing.T) {
	for name, tc := range map[string]struct {
		messages []store.Message
		spent    bool
		want     store.TaskStatus
	}{
		"nothing waits":      {want: store.TaskStatusWaiting},
		"a person":           {messages: []store.Message{fromPerson("use a map")}, want: store.TaskStatusInProgress},
		"wallfacer":          {messages: []store.Message{fromWallfacer(store.AboutConflict, "it does not fit")}, want: store.TaskStatusInProgress},
		"the limit is spent": {messages: []store.Message{fromPerson("use a map")}, spent: true, want: store.TaskStatusWaiting},
	} {
		t.Run(name, func(t *testing.T) {
			b := newMailbox(t, store.TaskStatusWaiting)
			if tc.spent {
				limit := 100
				if err := errors.Join(
					b.EditTask(t.Context(), b.id, store.TaskEdit{Limits: store.TaskLimits{MaxInputTokens: &limit}}),
					b.AccumulateSubAgentUsage(t.Context(), b.id, store.SandboxActivityImplementation, store.TaskUsage{InputTokens: 100}),
				); err != nil {
					t.Fatal(err)
				}
			}
			if err := b.UpdateTaskStatus(t.Context(), b.id, store.TaskStatusInProgress); err != nil {
				t.Fatal(err)
			}
			for _, m := range tc.messages {
				b.post(m)
			}
			next, err := b.EndTurn(t.Context(), b.id, 5)
			if err != nil {
				t.Fatal(err)
			}
			if got := b.task().Status; next != tc.want || got != tc.want {
				t.Errorf("EndTurn = %q with the task %q, want %q", next, got, tc.want)
			}
		})
	}
	t.Run("a task that was cancelled stays so", func(t *testing.T) {
		b := newMailbox(t, store.TaskStatusCancelled)
		if next, err := b.EndTurn(t.Context(), b.id, 5); next != "" || err == nil || b.task().Status != store.TaskStatusCancelled {
			t.Errorf("EndTurn = %q, %v with the task %q", next, err, b.task().Status)
		}
	})
}

// A failed test does not make the task go on. A person who wrote meanwhile does,
// and then the agent hears of both.
func TestEndTest(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	for i, want := range []string{"signs are not read", "signs are read twice"} {
		if _, err := b.EndTest(t.Context(), b.id, "fail", want); err != nil {
			t.Fatal(err)
		}
		task := b.task()
		if task.Status != store.TaskStatusWaiting || task.LastTestResult != "fail" || task.TestFailCount != i+1 {
			t.Errorf("status %q, verdict %q, failed tests %d", task.Status, task.LastTestResult, task.TestFailCount)
		}
		b.wantWaiting(want)
		// The next test starts from nothing.
		if err := errors.Join(b.UpdateTaskTestRun(t.Context(), b.id, true, ""), b.UpdateTaskStatus(t.Context(), b.id, store.TaskStatusInProgress)); err != nil {
			t.Fatal(err)
		}
		b.wantWaiting()
	}
	b.post(fromPerson("use a map"))
	if next, err := b.EndTest(t.Context(), b.id, "fail", "signs are lost"); next != store.TaskStatusInProgress || err != nil {
		t.Fatalf("EndTest = %q, %v, want the task to go on", next, err)
	}
	task := b.task()
	if task.Status != store.TaskStatusInProgress || task.IsTestRun || task.LastTestResult != "" || task.TestFailCount != 0 {
		t.Errorf("status %q, tests %v, verdict %q, failed tests %d", task.Status, task.IsTestRun, task.LastTestResult, task.TestFailCount)
	}
	b.wantWaiting("use a map", "signs are lost")
}

func TestWake(t *testing.T) {
	always := func(*store.Task) bool { return true }
	b := newMailbox(t, store.TaskStatusInProgress)
	if _, err := b.EndTest(t.Context(), b.id, "fail", "signs are not read"); err != nil {
		t.Fatal(err)
	}
	if woke, err := b.Wake(t.Context(), b.id, (*store.Task).HasNews); woke || err != nil {
		t.Errorf("Wake by a failed test = %v, %v, want the task to wait for its person", woke, err)
	}
	if woke, err := b.Wake(t.Context(), b.id, always); !woke || err != nil {
		t.Fatalf("Wake = %v, %v", woke, err)
	}
	if task := b.task(); task.Status != store.TaskStatusInProgress || task.TestFailCount != 1 {
		t.Errorf("status %q, failed tests %d; want in progress and 1, because no person spoke", task.Status, task.TestFailCount)
	}
	if woke, err := b.Wake(t.Context(), b.id, always); woke || err != nil {
		t.Errorf("Wake of a task in progress = %v, %v", woke, err)
	}
	if _, err := b.Wake(t.Context(), uuid.New(), always); err == nil {
		t.Error("Wake of an unknown task succeeded")
	}
}

// A message is on the task until its turn has an answer. So a restart gives it
// once, also when the agent was started but did not get to answer.
func TestGiveMessages(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	b.post(fromPerson("use a map"))
	b.restart()

	given, err := b.GiveMessages(t.Context(), b.id, 3)
	if err != nil || len(given) != 1 || given[0].Text != "use a map" || given[0].Turn != 3 {
		t.Fatalf("GiveMessages = %+v, %v", given, err)
	}
	b.wantWaiting()
	b.post(fromPerson("and sort it"))

	b.restart() // the turn had no answer
	given, err = b.GiveMessages(t.Context(), b.id, 4)
	if err != nil || !slices.Equal(texts(given), []string{"use a map", "and sort it"}) {
		t.Fatalf("GiveMessages = %+v, %v", given, err)
	}
	b.post(fromPerson("and count it"))
	if err := b.MessagesRead(t.Context(), b.id); err != nil {
		t.Fatal(err)
	}
	b.wantWaiting("and count it")
	if got := texts(b.task().Inbox); !slices.Equal(got, []string{"and count it"}) {
		t.Errorf("on the task: %q", got)
	}

	// The timeline has each of them once, with the turn it was given in.
	events, err := b.GetEvents(t.Context(), b.id)
	if err != nil {
		t.Fatal(err)
	}
	turns := map[string][]int{}
	for _, ev := range events {
		var m store.Message
		if ev.EventType != store.EventTypeMessage {
			continue
		}
		if err := json.Unmarshal(ev.Data, &m, jsonopt.Read); err != nil {
			t.Fatal(err)
		}
		turns[m.Text] = append(turns[m.Text], m.Turn)
	}
	if !slices.Equal(turns["use a map"], []int{3}) || !slices.Equal(turns["and sort it"], []int{4}) || len(turns) != 2 {
		t.Errorf("turns of the messages on the timeline: %v", turns)
	}
}

func TestTakeBack(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	first, second := b.post(fromPerson("use a map")), b.post(fromPerson("and sort it"))
	if err := b.TakeBack(t.Context(), b.id, second.Message.ID); err != nil {
		t.Fatal(err)
	}
	b.wantWaiting("use a map")
	if _, err := b.GiveMessages(t.Context(), b.id, 1); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]uuid.UUID{"given": first.Message.ID, "taken back": second.Message.ID} {
		if err := b.TakeBack(t.Context(), b.id, id); !errors.Is(err, store.ErrMessageGone) {
			t.Errorf("TakeBack of a message that was %s = %v, want ErrMessageGone", name, err)
		}
	}
}

// What was told once is remembered with the task, and is news again when the
// message is taken back before the agent has it.
func TestPost_RemembersTheNews(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	told := func(want ...string) {
		t.Helper()
		task, err := b.GetTask(t.Context(), b.id)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(task.Told, want) {
			t.Errorf("told = %q, want %q", task.Told, want)
		}
	}
	b.post(store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "the lint failed", News: []string{"checks:c1"}})
	second := b.post(store.Message{From: store.Sender{Kind: store.FromPerson}, Text: "anna asks for a map", News: []string{"review:1", "review:2"}})
	told("checks:c1", "review:1", "review:2")
	if err := b.TakeBack(t.Context(), b.id, second.Message.ID); err != nil {
		t.Fatal(err)
	}
	told("checks:c1")
}

// A new attempt hears what people said and not what was wrong with the work that
// is given up.
func TestRetryKeepsWhatPeopleSaid(t *testing.T) {
	b := newMailbox(t, store.TaskStatusInProgress)
	b.post(fromWallfacer(store.AboutConflict, "it does not fit"))
	b.post(fromPerson("use a map"))
	if err := b.UpdateTaskStatus(t.Context(), b.id, store.TaskStatusFailed); err != nil {
		t.Fatal(err)
	}
	if err := b.ResetTaskForRetry(t.Context(), b.id, "count the signs", false); err != nil {
		t.Fatal(err)
	}
	b.wantWaiting("use a map")
}

// A task that an earlier version stored had what a failed test said in a field
// of its own.
func TestOldTaskKeepsWhatItsTestSaid(t *testing.T) {
	b := oldTask(t, `"schema_version":3,"status":"waiting","last_test_result":"fail","test_fail_count":2,
		"pending_test_feedback":"signs are not read"`)
	file := filepath.Join(b.dir, b.id.String(), "task.json")
	old, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second start reads what the first one has written
		b.wantWaiting("signs are not read")
		if m := b.task().Inbox[0]; m.About != store.AboutTest || m.From.Kind != store.FromWallfacer || m.ID == uuid.Nil {
			t.Errorf("message = %+v", m)
		}
		b.restart()
	}
	if raw, err := os.ReadFile(file); err != nil || slices.Contains([]string{"", string(old)}, string(raw)) {
		t.Errorf("the task was not stored in the new form: %v", err)
	}
}

// oldTask is a store with a task as an earlier version wrote it. fields are the
// ones that the test is about.
func oldTask(t *testing.T, fields string) *mailbox {
	t.Helper()
	dir, id := t.TempDir(), uuid.New()
	old := `{"id":"` + id.String() + `","prompt":"count the signs","session_id":"s1","result":"done","turns":2,"timeout":60,
		"created_at":"2026-01-02T03:04:05Z","updated_at":"2026-01-02T03:05:05Z","auto_retry_budget":{},"position":0,"usage":{},` + fields + `}`
	if err := os.MkdirAll(filepath.Join(dir, id.String()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id.String(), "task.json"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := storetest.NewFileStore(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	return &mailbox{Store: s, t: t, dir: dir, id: id}
}
