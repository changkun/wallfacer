// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/workspace"
)

// marks says in every text and every number of a task which field it is of, so that one that is
// found somewhere else says where it is from. A field that is added later is marked, too.
type marks struct {
	numbers map[string]string // the fields by their numbers
}

var (
	text   = regexp.MustCompile(`leaked\.[\w.]*\w`)
	number = regexp.MustCompile(`\b99\d{5}\b`)
	moment = reflect.TypeFor[time.Time]()
	ident  = reflect.TypeFor[uuid.UUID]()
)

func (m *marks) fill(v reflect.Value, field string) {
	switch {
	case v.Type() == moment:
		v.Set(reflect.ValueOf(time.Now().Truncate(time.Second)))
		return
	case v.Type() == ident:
		v.Set(reflect.ValueOf(uuid.New()))
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString("leaked" + field)
	case reflect.Int, reflect.Int64:
		n := 9900000 + len(m.numbers)
		m.numbers[fmt.Sprint(n)] = field
		v.SetInt(int64(n))
	case reflect.Float64:
		n := 9900000 + len(m.numbers)
		m.numbers[fmt.Sprint(n)] = field
		v.SetFloat(float64(n))
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		m.fill(v.Elem(), field)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		m.fill(v.Index(0), field)
	case reflect.Map:
		key, value := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		m.fill(key, field+".key")
		m.fill(value, field)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(key, value)
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Type().Field(i); f.IsExported() {
				m.fill(v.Field(i), field+"."+f.Name)
			}
		}
	}
}

// in returns the fields of which something is in what was sent.
func (m *marks) in(sent []byte) []string {
	found := []string{}
	for _, mark := range text.FindAllString(string(sent), -1) {
		found = append(found, mark[len("leaked."):])
	}
	for _, n := range number.FindAllString(string(sent), -1) {
		if field, ok := m.numbers[n]; ok {
			found = append(found, field[1:])
		}
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// hasMarked has the requests be about a new workspace of this folder. It has one task, of which
// every field has something in it but what change takes out.
func (a *api) hasMarked(t *testing.T, status store.TaskStatus, folder string, change ...func(*store.Task)) (*store.Task, *marks) {
	t.Helper()
	task, m := new(store.Task), &marks{numbers: map[string]string{}}
	m.fill(reflect.ValueOf(task).Elem(), "")
	// What decides whether others have the task at all.
	task.Status, task.Kind, task.Archived, task.Shared, task.TakesBack = status, store.TaskKindTask, false, nil, nil
	task.Project = ""
	task.WorktreePaths = map[string]string{folder: "leaked.WorktreePaths"}
	task.CommitHashes = map[string]string{folder: "leaked.CommitHashes"}
	for repository, pull := range task.Pulls {
		pull.URL = "https://example.com/" + pull.URL // no other address is passed on
		task.Pulls[repository] = pull
	}
	if status == store.TaskStatusBacklog {
		task.WorktreePaths, task.CommitHashes = nil, nil
	}

	for _, of := range change {
		of(task)
	}
	text, err := json.Marshal(task, jsonopt.Write)
	must(t, err)
	// It has to be there before anybody can open the workspace.
	ws, err := a.m.Create("", []string{folder}, "", func(ws *workspace.Workspace) error {
		dir := filepath.Join(a.config, "data", ws.DataKey, task.ID.String())
		return errors.Join(os.MkdirAll(filepath.Join(dir, "files"), 0o700),
			os.WriteFile(filepath.Join(dir, "files", task.Files[0].Name), []byte("leaked.Files.content"), 0o600),
			os.WriteFile(filepath.Join(dir, "task.json"), text, 0o600))
	})
	must(t, err)
	a.ws = ws.ID
	return task, m
}

// line is what is between a computer and the server, and has all that the computer sends.
type line struct {
	mu   sync.Mutex
	sent bytes.Buffer
}

// to returns the address of the line to a server, whose own can change.
func (l *line) to(t *testing.T, server *string) string {
	t.Helper()
	front := httptest.NewServer(&httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			if at, err := url.Parse(*server); err == nil { // else the request has no host and fails
				r.SetURL(at)
			}
		},
		Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			var body []byte
			if r.Body != nil {
				var err error
				body, err = io.ReadAll(r.Body)
				if err != nil {
					return nil, err
				}
				r.Body = io.NopCloser(bytes.NewReader(body))
			}
			l.mu.Lock()
			fmt.Fprintf(&l.sent, "%s %s %v\n%s\n", r.Method, r.URL, r.Header, body)
			l.mu.Unlock()
			return http.DefaultTransport.RoundTrip(r)
		}),
	})
	t.Cleanup(front.Close)
	return front.URL
}

func (l *line) all() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	return bytes.Clone(l.sent.Bytes())
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// The board of a team has what a person wrote of a task and how it stands. What an agent did
// and said, where that is, and what it cost stay on the computer.
func TestWhatLeaves_ToTheBoardOfATeam(t *testing.T) {
	for _, status := range []store.TaskStatus{store.TaskStatusBacklog, store.TaskStatusWaiting, store.TaskStatusFailed} {
		t.Run(string(status), func(t *testing.T) {
			o := newOffice(t)
			ada := o.hers
			task, m := ada.hasMarked(t, status, ada.folder)
			ada.moveTo(ada.ws)
			id := o.share()
			ada.card(id, task.Title, anyCard)
			if status == store.TaskStatusWaiting {
				must(t, ada.s.Accept(t.Context(), task.ID, store.Acceptance{By: store.TriggerUser}))
				must(t, ada.s.Landed(t.Context(), task.ID, store.Following{}))
				ada.card(id, task.Title, func(k teamboard.Task) bool { return k.Status == teamboard.Done })
			}
			want := []string{"Criteria", "Files.Name", "Files.Size", "Files.Type", "Files.content", "Prompt", "Pulls.URL", "Tags", "Title"}
			if got := m.in(ada.sends.all()); !slices.Equal(got, want) {
				t.Errorf("the server is sent %v, want %v", got, want)
			}
		})
	}
}

// A workspace that is shown says less of a task than a board does, since nobody wrote it for
// others.
func TestWhatLeaves_OfAWorkspaceThatIsShown(t *testing.T) {
	for _, status := range []store.TaskStatus{store.TaskStatusBacklog, store.TaskStatusWaiting, store.TaskStatusDone} {
		t.Run(string(status), func(t *testing.T) {
			shows(t, func(t *testing.T, a *api, others *team) {
				_, m := a.hasMarked(t, status, a.folders(t)[0])
				a.show(t, "true")
				sent, err := json.Marshal(others.got(), jsonopt.Write)
				must(t, err)
				want := []string{"Pulls.URL", "Remarks.Name", "Remarks.Person", "Remarks.Text", "Title"}
				if got := m.in(sent); !slices.Equal(got, want) {
					t.Errorf("others are sent %v, want %v: %s", got, want, sent)
				}
			})
		})
	}
}

// A notice can reach Slack. It has the title of a task, and why it waits in words of Wallfacer.
func TestWhatLeaves_InANotice(t *testing.T) {
	for name, tc := range map[string]struct {
		status store.TaskStatus
		asks   bool
		want   []string
	}{
		"waiting for an answer": {status: store.TaskStatusWaiting, asks: true, want: []string{"Title"}},
		"waiting":               {status: store.TaskStatusWaiting, want: []string{"Landing.Stop.Text", "Title"}},
		"failed":                {status: store.TaskStatusFailed, asks: true, want: []string{"Title"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				a := newManagedAPI(t, t.TempDir())
				task, m := a.hasMarked(t, store.TaskStatusBacklog, a.folders(t)[0], func(t *store.Task) {
					t.Inbox, t.Asked, t.Pulls, t.Remarks = nil, nil, nil, nil // with these it waits for others
					t.QueuedAt = nil                                          // with this it starts
					t.HeldHooks = nil                                         // with this it goes on, because the file is not there
					t.Parts = store.PartsCount{}                              // with this it waits for its parts
					if !tc.asks {
						t.Question = "" // with this it is not at its landing
					}
				})
				a.openStore(t)
				told := a.listens(t, `{"notify_waiting":true}`)
				a.automate(t)
				time.Sleep(aMoment)
				must(t, a.s.ForceUpdateTaskStatus(t.Context(), task.ID, tc.status))
				time.Sleep(time.Hour) // more than any of them waits to be told
				said, err := json.Marshal(told(), jsonopt.Write)
				must(t, err)
				if got := m.in(said); !slices.Equal(got, tc.want) {
					t.Errorf("the notice has %v, want %v: %s", got, tc.want, said)
				}
			})
		})
	}
}
