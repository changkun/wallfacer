// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
)

// The search and the list of archived tasks find the same tasks for a text, and
// the board of the console does too (frontend/src/board/taskFilter.ts).
func TestTaskFilter(t *testing.T) {
	ctx := context.Background()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateTasks(ctx, []store.TaskCreateOptions{
		{Prompt: "The login flow times out under load", Tags: []string{"Bug", "priority:high"}},
		{Prompt: "Write the docs", Tags: []string{"needs review"}},
		{Prompt: "Draw a login button"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for i, title := range []string{"Fix timeout", "Docs", "Button"} {
		if err := s.UpdateTaskTitle(ctx, created[i].ID, title); err != nil {
			t.Fatal(err)
		}
		if err := s.SetTaskArchived(ctx, created[i].ID, true); err != nil {
			t.Fatal(err)
		}
	}
	const bug, docs, button = "Fix timeout", "Docs", "Button"
	names := func(tasks []*store.Task) []string {
		out := []string{}
		for _, task := range tasks {
			out = append(out, task.Title)
		}
		slices.Sort(out)
		return out
	}
	for text, want := range map[string][]string{
		"login":                          {button, bug},
		"LOAD login":                     {bug}, // every word, in any place
		"login nothing":                  {},
		"under the":                      {bug},
		"#bug":                           {bug}, // whatever the case
		"#bu":                            {},    // the whole tag
		"bu":                             {button, bug},
		"#bug #priority:high login":      {bug},
		"#bug docs":                      {},
		`#"needs review"`:                {docs},
		`#"Needs Review" write`:          {docs},
		`#"needs review`:                 {docs}, // not typed to the end yet
		`#"needs"`:                       {},
		"write\u3000docs":                {docs},
		created[1].ID.String()[:13]:      {docs}, // the beginning of the id
		created[1].ID.String()[1:14]:     {},
		"#bug " + created[0].ID.String(): {bug},
	} {
		found, err := s.SearchTasks(ctx, nil, text)
		if err != nil {
			t.Fatal(err)
		}
		var searched, archived []*store.Task
		for _, result := range found {
			searched = append(searched, result.Task)
		}
		page, err := s.ArchivedTasks(ctx, store.ArchiveQuery{Text: text, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		for i := range page.Tasks {
			archived = append(archived, &page.Tasks[i])
		}
		slices.Sort(want)
		if got := names(searched); !slices.Equal(got, want) {
			t.Errorf("%q: the search finds %q, want %q", text, got, want)
		}
		if got := names(archived); !slices.Equal(got, want) {
			t.Errorf("%q: the archive finds %q, want %q", text, got, want)
		}
	}

	// A text without a term is no filter for a list, and nothing to search for.
	for _, text := range []string{"", "  ", "#", `#""`} {
		page, err := s.ArchivedTasks(ctx, store.ArchiveQuery{Text: text, Limit: 10})
		if err != nil || page.Total != 3 {
			t.Errorf("%q: the archive has %d tasks, %v, want all 3", text, page.Total, err)
		}
		if found, err := s.SearchTasks(ctx, nil, text); err != nil || len(found) != 0 {
			t.Errorf("%q: the search finds %d, %v, want none", text, len(found), err)
		}
	}
}

// A result says where its first word was found, or its tag. Some letters take
// more bytes in lower case, so the place of a word in that is no place in the
// text.
func TestSearchTasks_Snippet(t *testing.T) {
	ctx := context.Background()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	task, err := s.CreateTaskWithOptions(ctx, store.TaskCreateOptions{Prompt: strings.Repeat("Ⱥ", 500) + " read numbers", Tags: []string{"Needs review"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskTitle(ctx, task.ID, "Parser"); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string][2]string{
		"numbers parser":         {"prompt", "numbers"},
		"parser numbers":         {"title", "Parser"},
		`#"needs review"`:        {"tags", "Needs review"},
		`#"needs review" parser`: {"title", "Parser"},
		task.ID.String()[:9]:     {"id", task.ID.String()},
	} {
		found, err := s.SearchTasks(ctx, nil, text)
		if err != nil || len(found) != 1 {
			t.Fatalf("%q: found %v, %v, want the task", text, found, err)
		}
		if got := found[0]; got.MatchedField != want[0] || !strings.Contains(got.Snippet, want[1]) {
			t.Errorf("%q: found in %s: %q, want in %s: %q", text, got.MatchedField, got.Snippet, want[0], want[1])
		}
	}
}

// The search holds the tasks a person may see, the last changed first.
func TestSearchTasks_WhoSeesWhat(t *testing.T) {
	ctx := context.Background()
	s, err := storetest.NewFileStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	created, err := s.CreateTasks(ctx, []store.TaskCreateOptions{
		{Prompt: "parser one", OrgID: "globex"}, {Prompt: "parser two", OrgID: "acme"}, {Prompt: "parser three", OrgID: "globex"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateTaskTitle(ctx, created[0].ID, "changed"); err != nil {
		t.Fatal(err)
	}
	found, err := s.SearchTasks(ctx, &store.Principal{Sub: "bob", OrgID: "globex"}, "parser")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 2 || found[0].ID != created[0].ID || found[1].ID != created[2].ID {
		t.Errorf("found %v, want the two of the organization, the changed one first", found)
	}
}
