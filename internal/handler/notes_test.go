// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/handler"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/spec/spectest"
	"latere.ai/x/wallfacer/internal/store"
)

// body is a value as the body of a request.
func body(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v, jsonopt.Write)
	must(t, err)
	return string(data)
}

// note makes a note and returns it.
func (a *api) note(t *testing.T, fields map[string]any) notes.Note {
	t.Helper()
	rec := a.do(http.MethodPost, "/notes", body(t, fields))
	wantReply(t, rec, http.StatusCreated, `"id":`)
	return decode[notes.Note](t, rec)
}

func (a *api) readNote(t *testing.T, id string) notes.Note {
	t.Helper()
	rec := a.do(http.MethodGet, "/notes/"+id, "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[notes.Note](t, rec)
}

func (a *api) listNotes(t *testing.T, query string) []notes.Entry {
	t.Helper()
	rec := a.do(http.MethodGet, "/notes"+query, "")
	wantReply(t, rec, http.StatusOK, "")
	return decode[struct{ Notes []notes.Entry }](t, rec).Notes
}

// TestNotes makes, finds, changes and deletes notes of a workspace.
func TestNotes(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	if list := a.listNotes(t, ""); list == nil || len(list) != 0 {
		t.Errorf("a new workspace has the notes %+v", list)
	}
	plan := a.note(t, map[string]any{"title": "Plan", "text": "Ship **it**.", "at": "2026-12-21T10:00:00+01:00"})
	a.note(t, map[string]any{})
	if list := a.listNotes(t, ""); len(list) != 2 || list[1].ID != "2026-12-21-plan" || list[1].About != "Ship **it**." {
		t.Errorf("the notes are %+v", list)
	}
	if list := a.listNotes(t, "?q=PLAN+ship"); len(list) != 1 || list[0].ID != plan.ID {
		t.Errorf("the search finds %+v", list)
	}

	save := func(text string) string {
		return body(t, map[string]any{"title": "Plan", "text": text, "version": plan.Version})
	}
	wantReply(t, a.do(http.MethodPut, "/notes/"+plan.ID, save("One.")), http.StatusOK, `"text":"One."`)
	rec := a.do(http.MethodPut, "/notes/"+plan.ID, save("Two."))
	wantReply(t, rec, http.StatusConflict, `"code":"note_changed"`)
	var now notes.Note
	raw, err := json.Marshal(decode[httpjson.ErrorEnvelope](t, rec).Error.Details["note"], jsonopt.Write)
	must(t, err)
	must(t, json.Unmarshal(raw, &now, jsonopt.Read))
	if want := a.readNote(t, plan.ID); now.Text != "One." || now.Version != want.Version {
		t.Errorf("the conflict has %+v, want %+v", now, want)
	}

	// The notes of a workspace are its own.
	first := a.ws
	a.ws = a.createWorkspace(t, "Other", t.TempDir()).ID
	wantReply(t, a.do(http.MethodGet, "/notes/"+plan.ID, ""), http.StatusNotFound, `"code":"note_not_found"`)
	a.ws = first

	wantReply(t, a.do(http.MethodDelete, "/notes/"+plan.ID, ""), http.StatusNoContent, "")
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		wantReply(t, a.do(method, "/notes/"+plan.ID, ""), http.StatusNotFound, `"code":"note_not_found"`)
	}
}

// TestNotes_Transcript adds what another program wrote down to a note.
func TestNotes_Transcript(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	n := a.note(t, map[string]any{"transcript": "WEBVTT\n\n00:01.500 --> 00:02.000\n<v Anna>Hello.</v>\n"})
	if !n.Transcript || !slices.Equal(n.People, []string{"Anna"}) {
		t.Errorf("the note is %+v", n)
	}
	wantReply(t, a.do(http.MethodPost, "/notes/"+n.ID+"/transcript", body(t, map[string]any{"text": "Ben: <b>Bye</b>."})), http.StatusOK, `"people":["Anna","Ben"]`)
	wantReply(t, a.do(http.MethodGet, "/notes/"+n.ID+"/transcript", ""), http.StatusOK,
		`{"lines":[{"at":1,"speaker":"Anna","text":"Hello."},{"speaker":"Ben","text":"\u003cb\u003eBye\u003c/b\u003e."}]}`)
	for code, text := range map[string]string{
		"transcript_too_long": strings.Repeat("a word ", notes.LongestTranscript/7+1), "transcript_not_text": "PK\x03\x04\x00", "transcript_empty": " \n",
	} {
		for _, path := range []string{"/notes", "/notes/" + n.ID + "/transcript"} {
			field := map[string]string{"/notes": "transcript"}[path]
			if field == "" {
				field = "text"
			}
			wantReply(t, a.do(http.MethodPost, path, body(t, map[string]any{field: text})), http.StatusUnprocessableEntity, `"code":"`+code+`"`)
		}
	}
	if list := a.listNotes(t, ""); len(list) != 1 {
		t.Errorf("a transcript that was refused made a note: %+v", list)
	}
}

// writes has the agent answer the write-up of a note with these things to do.
func (a *api) writes(t *testing.T, todo ...map[string]string) (asked *[]string) {
	t.Helper()
	for i := range todo {
		for _, field := range []string{"prompt", "for", "kind", "source", "same"} {
			if _, ok := todo[i][field]; !ok {
				todo[i][field] = map[string]string{"prompt": "Do it.", "kind": "task", "source": "Ship it."}[field]
			}
		}
	}
	text := body(t, map[string]any{"title": "T", "summary": []string{"It was short."}, "decisions": []string{}, "questions": []string{}, "todo": append([]map[string]string{}, todo...)})
	asked = new([]string)
	a.r.AnswerFn = func(_ context.Context, activity store.SandboxActivity, prompt string) (runner.Answer, error) {
		*asked = append(*asked, prompt)
		return runner.Answer{Text: text, Usage: store.TurnUsageRecord{SubAgent: activity, CostUSD: 0.5, Sandbox: harness.Claude}}, nil
	}
	return asked
}

// writeUp has a note written up and returns it afterwards.
func (a *api) writeUp(t *testing.T, id string) notes.Note {
	t.Helper()
	wantReply(t, a.do(http.MethodPost, "/notes/"+id+"/write-up", ""), http.StatusAccepted, `"state":"writing"`)
	a.settle(t)
	return a.readNote(t, id)
}

// TestNotes_WriteUp has a note written up: the agent is told of what is open and nothing
// else, and what it used is on the account of the workspace.
func TestNotes_WriteUp(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	a := newManagedAPI(t, folder)
	spectest.Write(t, folder, "specs/dark-mode.md", specNamed("Dark mode"))
	for status, prompt := range map[store.TaskStatus]string{store.TaskStatusBacklog: "The open one", store.TaskStatusDone: "The finished one"} {
		task, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: prompt})
		must(t, err)
		must(t, a.s.ForceUpdateTaskStatus(t.Context(), task.ID, status))
	}
	asked := a.writes(t, map[string]string{"title": "Ship"}, map[string]string{"title": "dark mode"})
	n := a.note(t, map[string]any{"title": "Plan", "text": "Ship it."})
	n = a.writeUp(t, n.ID)
	if n.WriteUp.State != notes.Written || n.Text != "## Summary\n\nIt was short.\n\n## To do\n\n- Ship\n- dark mode\n\n## My notes\n\nShip it." {
		t.Errorf("the note is %+v", n)
	}
	if same := n.Proposals[1].Same; same == nil || *same != (notes.Link{Kind: notes.KindSpec, ID: "specs/dark-mode.md", Folder: folder, Title: "Dark mode"}) {
		t.Errorf("the second proposal has %+v", same)
	}
	prompt := (*asked)[0]
	if !strings.Contains(prompt, "The open one") || !strings.Contains(prompt, "Dark mode") || strings.Contains(prompt, "The finished one") {
		t.Errorf("the agent is asked\n%s", prompt)
	}
	rounds, err := store.ReadAgentSessionUsage(a.config, dataKey(t, a), time.Time{})
	if err != nil || len(rounds) != 1 || rounds[0].CostUSD != 0.5 || rounds[0].Turn != 1 || rounds[0].SubAgent != store.SandboxActivityNote {
		t.Errorf("the account has %+v, %v", rounds, err)
	}

	wantReply(t, a.do(http.MethodPost, "/notes/"+n.ID+"/write-up", ""), http.StatusConflict, `"code":"note_written_up"`)
	wantReply(t, a.do(http.MethodPost, "/notes/"+a.note(t, nil).ID+"/write-up", ""), http.StatusUnprocessableEntity, `"code":"note_empty"`)
	wantReply(t, a.do(http.MethodPost, "/notes/nothing/write-up", ""), http.StatusNotFound, `"code":"note_not_found"`)
}

// TestNotes_WriteUpFails checks what a note says when no agent could write it up.
func TestNotes_WriteUpFails(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	for problem, err := range map[notes.Problem]error{
		notes.AtLimit:  errors.Join(errors.New("note"), runner.ErrLimit),
		notes.NoAgent:  &executor.MissingBinaryError{Command: "claude"},
		notes.NoAnswer: errors.New("exit 1"),
	} {
		a.r.AnswerFn = func(context.Context, store.SandboxActivity, string) (runner.Answer, error) {
			return runner.Answer{}, err
		}
		n := a.writeUp(t, a.note(t, map[string]any{"text": "Ship it."}).ID)
		if n.WriteUp.State != notes.Failed || n.WriteUp.Problem != problem || n.Text != "Ship it." {
			t.Errorf("after %v the note is %+v", err, n)
		}
	}
}

// TestNotes_WriteUpAndRestart checks that a note says that its write-up was interrupted,
// when the server stops and when it ends without a word.
func TestNotes_WriteUpAndRestart(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	var asked sync.WaitGroup
	asked.Add(1)
	a.r.AnswerFn = func(ctx context.Context, _ store.SandboxActivity, _ string) (runner.Answer, error) {
		asked.Done()
		<-ctx.Done()
		return runner.Answer{}, ctx.Err()
	}
	n := a.note(t, map[string]any{"text": "Ship it."})
	wantReply(t, a.do(http.MethodPost, "/notes/"+n.ID+"/write-up", ""), http.StatusAccepted, "")
	asked.Wait()
	wantReply(t, a.do(http.MethodPost, "/notes/"+n.ID+"/write-up", ""), http.StatusConflict, `"code":"note_being_written_up"`)
	a = a.restart(t)
	if up := a.readNote(t, n.ID).WriteUp; up.State != notes.Failed || up.Problem != notes.Interrupted {
		t.Errorf("after the server stopped the note says %+v", up)
	}

	file := filepath.Join(a.config, "data", dataKey(t, a), "notes", n.ID, "note.json")
	data, err := os.ReadFile(file)
	must(t, err)
	must(t, os.WriteFile(file, []byte(strings.Replace(string(data), `"failed"`, `"writing"`, 1)), 0o600))
	if up := a.readNote(t, n.ID).WriteUp; up.State != notes.Writing {
		t.Fatalf("the note says %+v", up)
	}
	a = a.restart(t)
	if up := a.readNote(t, n.ID).WriteUp; up.State != notes.Failed || up.Problem != notes.Interrupted {
		t.Errorf("after the server crashed the note says %+v", up)
	}
}

// proposing returns a note with one proposal, and the path of that.
func (a *api) proposing(t *testing.T) (notes.Note, string) {
	t.Helper()
	a.writes(t, map[string]string{"title": "Ship version 2", "prompt": "Make the release."})
	n := a.writeUp(t, a.note(t, map[string]any{"text": "Ship it."}).ID)
	return n, "/notes/" + n.ID + "/proposals/" + n.Proposals[0].ID
}

// TestNotes_MakeATask checks that a proposal becomes one task in the backlog, which knows
// the note, and that it can be put aside.
func TestNotes_MakeATask(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	n, proposal := a.proposing(t)
	wantReply(t, a.do(http.MethodPut, proposal, `{"dismissed":true}`), http.StatusOK, `"dismissed":true`)
	wantReply(t, a.do(http.MethodPut, proposal, `{"dismissed":false}`), http.StatusOK, `"found":true}`)

	var presses sync.WaitGroup
	for range 4 {
		presses.Go(func() {
			if rec := a.do(http.MethodPost, proposal+"/task", ""); rec.Code != http.StatusOK {
				t.Errorf("answer = %d %s", rec.Code, rec.Body)
			}
		})
	}
	presses.Wait()
	tasks := a.s.ListTasks(t.Context(), true)
	if len(tasks) != 1 {
		t.Fatalf("there are %d tasks", len(tasks))
	}
	if got := tasks[0]; got.NoteID != n.ID || got.Title != "Ship version 2" || got.Prompt != "Make the release." || got.Status != store.TaskStatusBacklog {
		t.Errorf("the task is %+v", got)
	}
	if p := a.readNote(t, n.ID).Proposals[0]; p.Task != tasks[0].ID.String() {
		t.Errorf("the note says %+v", p)
	}

	wantReply(t, a.do(http.MethodDelete, taskPath(tasks[0].ID), ""), http.StatusNoContent, "")
	wantReply(t, a.do(http.MethodPost, proposal+"/task", ""), http.StatusOK, "")
	if again := a.s.ListTasks(t.Context(), true); len(again) != 1 || again[0].ID == tasks[0].ID {
		t.Errorf("after the task was deleted there are %+v", again)
	}
	for _, rec := range []string{"/notes/" + n.ID + "/proposals/nothing/task", "/notes/nothing/proposals/nothing/task"} {
		wantReply(t, a.do(http.MethodPost, rec, ""), http.StatusNotFound, `_not_found"`)
	}
}

// TestNotes_TaskOfAPerson checks that a task from a note belongs to who made it, and that
// an agent is not told of the tasks of others.
func TestNotes_TaskOfAPerson(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	_, err := a.s.CreateTaskWithOptions(t.Context(), store.TaskCreateOptions{Prompt: "A secret task", CreatedBy: "bob", OrgID: "other"})
	must(t, err)
	a.signIn(t, "alice", "org")
	asked := a.writes(t, map[string]string{"title": "Ship"})
	n := a.writeUp(t, a.note(t, map[string]any{"text": "Ship it."}).ID)
	if strings.Contains((*asked)[0], "A secret task") {
		t.Errorf("the agent is told of the task of somebody else:\n%s", (*asked)[0])
	}
	wantReply(t, a.do(http.MethodPost, "/notes/"+n.ID+"/proposals/"+n.Proposals[0].ID+"/task", ""), http.StatusOK, "")
	tasks := a.s.ListTasks(t.Context(), true)
	k := slices.IndexFunc(tasks, func(task store.Task) bool { return task.NoteID == n.ID })
	if k < 0 || tasks[k].CreatedBy != "alice" || tasks[k].OrgID != "org" {
		t.Errorf("the tasks are %+v", tasks)
	}
}

// TestNotes_TaskNotSaved checks that a proposal stays open when its task cannot be saved.
func TestNotes_TaskNotSaved(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	n, proposal := a.proposing(t)
	a.b.savesLeft = 0
	wantReply(t, a.do(http.MethodPost, proposal+"/task", ""), http.StatusInternalServerError, `"code":"task_not_saved"`)
	if p := a.readNote(t, n.ID).Proposals[0]; !p.Open() {
		t.Errorf("the note says %+v", p)
	}
}

// TestNotes_Spec checks that a note finds the spec that was written for a proposal.
func TestNotes_Spec(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	a := newManagedAPI(t, folder)
	n, _ := a.proposing(t)
	if n.Proposals[0].Spec != nil {
		t.Fatalf("the note says %+v", n.Proposals[0])
	}
	spectest.Write(t, folder, "specs/release.md", specNamed("Ship version 2"))
	if p := a.readNote(t, n.ID).Proposals[0]; p.Spec == nil || p.Spec.ID != "specs/release.md" || p.Spec.Folder != folder || p.Open() {
		t.Errorf("the note says %+v", p)
	}
}

// specNamed is the text of a spec with this title.
func specNamed(title string) string {
	return "---\ntitle: " + title + "\nstatus: drafted\neffort: small\ncreated: 2026-12-25\nupdated: 2026-12-25\nauthor: a\n---\n\n# " + title + "\n"
}

// TestNotes_OfAnEvent makes the note of an event and has it written up without a request,
// while nobody looks at the workspace.
func TestNotes_OfAnEvent(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.writes(t, map[string]string{"title": "Ship"})
	start := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	event := calendar.Event{Calendar: "own", UID: "u1", Title: "Planning", Start: start, End: start.Add(time.Hour), People: []calendar.Person{{Name: "Anna"}}}
	var made notes.Note
	must(t, a.h.AtWorkspace(a.ws, func(b *handler.Board) (err error) {
		if made, err = b.Notes().ForEvent(event); err != nil {
			return err
		}
		if made, err = b.Notes().AddTranscript(made.ID, []notes.Line{{At: time.Minute, Speaker: "Bob", Text: "Ship it."}}); err != nil {
			return err
		}
		made, err = b.WriteUp(t.Context(), made.ID)
		return err
	}))
	a.settle(t)
	n := a.readNote(t, made.ID)
	if n.Title != "Planning" || !n.At.Equal(start) || !slices.Equal(n.People, []string{"Anna", "Bob"}) || n.WriteUp.State != notes.Written || !n.Proposals[0].Found {
		t.Errorf("the note is %+v", n)
	}
	must(t, a.h.AtWorkspace(a.ws, func(b *handler.Board) error {
		again, err := b.Notes().ForEvent(event)
		if again.ID != made.ID {
			t.Errorf("the event has the second note %+v", again)
		}
		return err
	}))
	if err := a.h.AtWorkspace("nothing", func(*handler.Board) error { return nil }); err == nil {
		t.Error("a workspace that is not there was opened")
	}
}
