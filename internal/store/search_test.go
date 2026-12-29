// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/constants"
)

// createTaskWithTitle is a helper that creates a task and sets its title.
func createTaskWithTitle(t *testing.T, s *Store, prompt, title string) *Task {
	t.Helper()
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: prompt, Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	if err := s.UpdateTaskTitle(bg(), task.ID, title); err != nil {
		t.Fatalf("UpdateTaskTitle: %v", err)
	}
	task.Title = title
	return task
}

func TestSearchTasks_MatchTags(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "irrelevant prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Inject tags directly since CreateTask varargs are not exposed through handler.
	// Also update the search index so SearchTasks picks up the change.
	s.mu.Lock()
	s.tasks[task.ID].Tags = []string{"frontend", "search-unique-tag"}
	s.searchIndex[task.ID] = buildIndexEntry(s.tasks[task.ID], s.searchIndex[task.ID].oversightRaw)
	s.mu.Unlock()

	results, err := s.SearchTasks(bg(), nil, "search-unique-tag")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].ID != task.ID {
		t.Errorf("expected task %s, got %s", task.ID, results[0].ID)
	}
	if results[0].MatchedField != "tags" {
		t.Errorf("expected matched_field=tags, got %q", results[0].MatchedField)
	}
}

func TestSearchTasks_NoMatch(t *testing.T) {
	s := newTestStore(t)
	_, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "completely different content", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	results, err := s.SearchTasks(bg(), nil, "zzznomatch999")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if results == nil {
		t.Error("expected non-nil empty slice, got nil")
	}
	if len(results) != 0 {
		t.Errorf("expected 0 results, got %d", len(results))
	}
}

// TestSearchTasks_ShortText checks that a few letters are found at the beginning of a word only,
// also when the text has them in the middle of another one before.
func TestSearchTasks_ShortText(t *testing.T) {
	s := newTestStore(t)
	for _, prompt := range []string{"are there three rapid ones", "rapid calls of the api"} {
		if _, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: prompt, Kind: TaskKindTask}); err != nil {
			t.Fatal(err)
		}
	}
	for text, want := range map[string]int{"re": 0, "api": 1, "rapi": 2} {
		if got, err := s.SearchTasks(bg(), nil, text); err != nil || len(got) != want {
			t.Errorf("%q finds %d tasks, %v, want %d", text, len(got), err, want)
		}
	}
}

func TestSearchTasks_SnippetTruncation(t *testing.T) {
	s := newTestStore(t)
	// Build a very long prompt with the match in the middle.
	left := strings.Repeat("a", 200)
	right := strings.Repeat("b", 200)
	longPrompt := left + "NEEDLE" + right
	_, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: longPrompt, Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	results, err := s.SearchTasks(bg(), nil, "NEEDLE")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	snippet := results[0].Snippet
	// Snippet must be shorter than the full prompt (which is 406 chars).
	if len(snippet) >= len(longPrompt) {
		t.Errorf("expected snippet shorter than full prompt; got len=%d", len(snippet))
	}
	// Must still contain the match text (HTML-safe, no special chars here).
	if !strings.Contains(snippet, "NEEDLE") {
		t.Errorf("snippet does not contain match text: %q", snippet)
	}
	// Should have ellipsis on both sides.
	if !strings.Contains(snippet, "…") {
		t.Errorf("expected ellipsis in snippet: %q", snippet)
	}
}

func TestSearchTasks_Cap(t *testing.T) {
	s := newTestStore(t)
	// Create 60 tasks that all match the query.
	for i := range 60 {
		if _, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "captest-match content", Kind: TaskKindTask}); err != nil {
			t.Fatalf("CreateTask %d: %v", i, err)
		}
	}

	results, err := s.SearchTasks(bg(), nil, "captest-match")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) > constants.MaxSearchResults {
		t.Errorf("expected at most %d results, got %d", constants.MaxSearchResults, len(results))
	}
}

func TestLoadOversightText_InvalidJSON(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "some prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Write corrupt JSON directly to the oversight path.
	p := filepath.Join(s.dir, task.ID.String(), "oversight.json")
	if err := os.WriteFile(p, []byte("not-json{{{"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	_, err = s.LoadOversightText(task.ID)
	if err == nil {
		t.Error("expected error for invalid JSON, got nil")
	}
}

func TestSearchTasks_TitleBeatsPrompt(t *testing.T) {
	// When the query matches both title and prompt, title is reported.
	s := newTestStore(t)
	task := createTaskWithTitle(t, s, "shared-token in prompt too", "contains shared-token")

	results, err := s.SearchTasks(bg(), nil, "shared-token")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].ID != task.ID {
		t.Errorf("wrong task returned")
	}
	if results[0].MatchedField != "title" {
		t.Errorf("expected matched_field=title (cheapest wins), got %q", results[0].MatchedField)
	}
}

func TestSearchTasks_MatchOversightPhaseTitle(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "ordinary prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	oversight := TaskOversight{
		Status:      OversightStatusReady,
		GeneratedAt: time.Now(),
		Phases: []OversightPhase{
			{Title: "phase-title-needle", Summary: "unrelated summary"},
		},
	}
	if err := s.SaveOversight(task.ID, oversight); err != nil {
		t.Fatalf("SaveOversight: %v", err)
	}

	results, err := s.SearchTasks(bg(), nil, "phase-title-needle")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	if results[0].MatchedField != "oversight" {
		t.Errorf("expected matched_field=oversight, got %q", results[0].MatchedField)
	}
}

func TestSearchTasks_SnippetHTMLEscaping(t *testing.T) {
	s := newTestStore(t)
	_, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: `prompt with <script>alert("xss")</script> content`, Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	results, err := s.SearchTasks(bg(), nil, "script")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result, got %d", len(results))
	}
	snippet := results[0].Snippet
	// Raw < and > must not appear in the snippet.
	if strings.Contains(snippet, "<script>") {
		t.Errorf("snippet contains unescaped HTML: %q", snippet)
	}
	if !strings.Contains(snippet, "&lt;script&gt;") {
		t.Errorf("snippet missing HTML-escaped tag: %q", snippet)
	}
}

// TestBuildSnippet_NoEllipsis verifies short source strings have no ellipsis.
func TestBuildSnippet_NoEllipsis(t *testing.T) {
	src := "hello needle world"
	idx := strings.Index(src, "needle")
	snippet := buildSnippet(src, idx, len("needle"))
	if strings.Contains(snippet, "…") {
		t.Errorf("short source should have no ellipsis, got: %q", snippet)
	}
	if !strings.Contains(snippet, "needle") {
		t.Errorf("snippet must contain the match: %q", snippet)
	}
}

// --- Index consistency tests ---

// TestSearchIndex_UpdateTaskTitle verifies the search index is updated when a
// task's title changes via UpdateTaskTitle.
func TestSearchIndex_UpdateTaskTitle(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "some prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Title is initially empty; searching for "new-title-xyz" should return nothing.
	results, err := s.SearchTasks(bg(), nil, "new-title-xyz")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results before title update, got %d", len(results))
	}

	if err := s.UpdateTaskTitle(bg(), task.ID, "new-title-xyz"); err != nil {
		t.Fatalf("UpdateTaskTitle: %v", err)
	}

	results, err = s.SearchTasks(bg(), nil, "new-title-xyz")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result after title update, got %d", len(results))
	}
	if results[0].MatchedField != "title" {
		t.Errorf("expected matched_field=title, got %q", results[0].MatchedField)
	}
}

// TestSearchIndex_EditTask verifies the search index is updated when a
// task's prompt changes via EditTask.
func TestSearchIndex_EditTask(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "original prompt content", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	newPrompt := "completely-different-backlog-prompt"
	if err := s.EditTask(bg(), task.ID, TaskEdit{Prompt: &newPrompt}); err != nil {
		t.Fatalf("EditTask: %v", err)
	}

	// Old prompt must not match.
	results, err := s.SearchTasks(bg(), nil, "original prompt content")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results for old prompt, got %d", len(results))
	}

	// New prompt must match via prompt.
	results, err = s.SearchTasks(bg(), nil, "completely-different-backlog-prompt")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result for new prompt, got %d", len(results))
	}
	if results[0].MatchedField != "prompt" {
		t.Errorf("expected matched_field=prompt, got %q", results[0].MatchedField)
	}
}

// TestSearchIndex_SaveOversight verifies the search index is updated when
// oversight is saved via SaveOversight without requiring a store restart.
func TestSearchIndex_SaveOversight(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "ordinary prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Before saving oversight, the needle must not match.
	results, err := s.SearchTasks(bg(), nil, "live-oversight-needle")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results before SaveOversight, got %d", len(results))
	}

	oversight := TaskOversight{
		Status:      OversightStatusReady,
		GeneratedAt: time.Now(),
		Phases: []OversightPhase{
			{Title: "Phase A", Summary: "live-oversight-needle present here"},
		},
	}
	if err := s.SaveOversight(task.ID, oversight); err != nil {
		t.Fatalf("SaveOversight: %v", err)
	}

	// After saving, SearchTasks must find it without a store restart.
	results, err = s.SearchTasks(bg(), nil, "live-oversight-needle")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result after SaveOversight, got %d", len(results))
	}
	if results[0].MatchedField != "oversight" {
		t.Errorf("expected matched_field=oversight, got %q", results[0].MatchedField)
	}
}

// TestSearchIndex_LoadAll verifies that the search index is populated from disk
// (including oversight) when a Store is opened against an existing data directory.
func TestSearchIndex_LoadAll(t *testing.T) {
	dir := t.TempDir()

	// Create a store, populate a task with oversight, then close it.
	s1, err := newTestFileStore(t, dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	task, err := s1.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "loadall-prompt", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}
	oversight := TaskOversight{
		Status:      OversightStatusReady,
		GeneratedAt: time.Now(),
		Phases: []OversightPhase{
			{Title: "Boot Phase", Summary: "loadall-oversight-needle here"},
		},
	}
	if err := s1.SaveOversight(task.ID, oversight); err != nil {
		t.Fatalf("SaveOversight: %v", err)
	}

	// Open a second Store against the same directory to simulate a server restart.
	s2, err := newTestFileStore(t, dir)
	if err != nil {
		t.Fatalf("NewStore (second): %v", err)
	}

	results, err := s2.SearchTasks(bg(), nil, "loadall-oversight-needle")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result after reload, got %d", len(results))
	}
	if results[0].MatchedField != "oversight" {
		t.Errorf("expected matched_field=oversight, got %q", results[0].MatchedField)
	}
}

// TestSearchIndex_DeleteTask verifies that deleting a task removes its entry
// from the search index.
func TestSearchIndex_DeleteTask(t *testing.T) {
	s := newTestStore(t)
	task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "delete-me-needle", Kind: TaskKindTask})
	if err != nil {
		t.Fatalf("CreateTask: %v", err)
	}

	// Confirm it's searchable before deletion.
	results, err := s.SearchTasks(bg(), nil, "delete-me-needle")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("expected 1 result before delete, got %d", len(results))
	}

	if err := s.DeleteTask(bg(), task.ID, ""); err != nil {
		t.Fatalf("DeleteTask: %v", err)
	}

	results, err = s.SearchTasks(bg(), nil, "delete-me-needle")
	if err != nil {
		t.Fatalf("SearchTasks: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("expected 0 results after delete, got %d", len(results))
	}

	// Verify the index entry was removed from the map.
	s.mu.RLock()
	_, inIndex := s.searchIndex[task.ID]
	s.mu.RUnlock()
	if inIndex {
		t.Error("search index entry should have been removed on DeleteTask")
	}
}

func TestRestoreTask_WithOversight(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "oversight restore"})
	s.SaveOversight(task.ID, TaskOversight{Status: OversightStatusReady, Phases: []OversightPhase{{Title: "P1", Summary: "Did stuff"}}}) //nolint:errcheck
	s.DeleteTask(bg(), task.ID, "test")                                                                                                  //nolint:errcheck
	s.RestoreTask(bg(), task.ID)                                                                                                         //nolint:errcheck
	results, _ := s.SearchTasks(bg(), nil, "did stuff")
	found := false
	for _, r := range results {
		if r.ID == task.ID {
			found = true
		}
	}
	if !found {
		t.Error("expected restored task in search")
	}
}

// --- Benchmarks ---

// BenchmarkSearchTasks_Indexed measures SearchTasks using the in-memory index.
// Run with: go test -bench=BenchmarkSearchTasks -benchmem ./internal/store/
func BenchmarkSearchTasks_Indexed(b *testing.B) {
	s, err := newTestFileStore(b, b.TempDir())
	if err != nil {
		b.Fatalf("NewStore: %v", err)
	}

	// Create 500 tasks, half with oversight, to simulate a loaded board.
	for i := range 500 {
		task, err := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: fmt.Sprintf("benchmark task prompt number %d with various keywords", i), Kind: TaskKindTask})
		if err != nil {
			b.Fatalf("CreateTask: %v", err)
		}
		if i%2 == 0 {
			oversight := TaskOversight{
				Status:      OversightStatusReady,
				GeneratedAt: time.Now(),
				Phases: []OversightPhase{
					{Title: fmt.Sprintf("Phase %d", i), Summary: fmt.Sprintf("oversight summary for task %d with searchable content", i)},
				},
			}
			if err := s.SaveOversight(task.ID, oversight); err != nil {
				b.Fatalf("SaveOversight: %v", err)
			}
		}
	}

	for b.Loop() {
		if _, err := s.SearchTasks(bg(), nil, "keywords"); err != nil {
			b.Fatalf("SearchTasks: %v", err)
		}
	}
}
