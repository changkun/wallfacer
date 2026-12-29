// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package lineartest is a Linear for tests. It knows the questions that the package linear
// asks, and refuses in the forms in which Linear does.
package lineartest

import (
	"cmp"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/pkg/httpjson"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// The person whose key it is, and what the addresses in their workspace begin with.
const (
	Key       = "lin_api_only-for-tests"
	Person    = "Mara Lind"
	Workspace = "acme"
)

// An Issue is one that the server has. Its team is in its name.
type Issue struct {
	Name, Title, Text string
	Formerly          []string // the names that it had in other teams
	Author            string   // "" for a program
	Mine              bool
	Taken             bool   // somebody else is to do it
	State             string // the type of its state, "started" when it is empty
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Labels            []Label
	Edits             []Edit
	Comments          []Comment
}

// A Label was set on an issue. Without a time the issue had it from the beginning.
type Label struct {
	Name string
	Edit
}

// An Edit was made to an issue at a time, by a person or by a program when By is "".
type Edit struct {
	By string
	At time.Time
}

// A Comment is what somebody has written below an issue.
type Comment struct {
	Author, Text string
	Outside      bool // the author is not in the workspace
}

func (i Issue) team() string {
	key, _, _ := strings.Cut(i.Name, "-")
	return key
}

// A Refusal is how the server answers in place of what it has.
type Refusal struct {
	Status int
	// Type and Code are what an error says that has the status of a success. Without them
	// the answer has none.
	Type, Code string
	RetryAfter int
}

// The ways in which Linear refuses.
var (
	WrongKey    = Refusal{Status: http.StatusUnauthorized, Type: "authentication error", Code: "AUTHENTICATION_ERROR"}
	Forbidden   = Refusal{Status: http.StatusOK, Type: "forbidden", Code: "FORBIDDEN"}
	TooMany     = Refusal{Status: http.StatusTooManyRequests, Type: "ratelimited", Code: "RATELIMITED", RetryAfter: 60}
	Unavailable = Refusal{Status: http.StatusServiceUnavailable}
	noSuchIssue = Refusal{Status: http.StatusOK, Type: "invalid input", Code: "INPUT_ERROR"}
)

// Server is a Linear with one workspace and one person, who is in its teams.
type Server struct {
	URL string

	mu       sync.Mutex
	teams    map[string]string // the names by their keys
	issues   []Issue
	refusals map[string]Refusal
	asked    []string
}

// New starts a server that ends with the test. teams are the keys of its teams, whose names
// are "Team" and the key.
func New(t testing.TB, teams ...string) *Server {
	s := &Server{teams: map[string]string{}, refusals: map[string]Refusal{}}
	for _, key := range teams {
		s.teams[key] = "Team " + key
	}
	server := httptest.NewServer(http.HandlerFunc(s.serve))
	t.Cleanup(server.Close)
	s.URL = server.URL
	return s
}

// Set gives the server its issues.
func (s *Server) Set(issues ...Issue) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.issues = issues
}

// Add gives the server one more issue.
func (s *Server) Add(issue Issue) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.issues = append(s.issues, issue)
}

// Refuse has the server refuse a question, by the name of its first field or by "" for each
// of them, until the refusal is the zero one.
func (s *Server) Refuse(field string, how Refusal) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refusals[field] = how
}

// Asked returns the first field of each question since the last time.
func (s *Server) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	asked := s.asked
	s.asked = nil
	return asked
}

// State returns the type of the state of an issue, or "" when there is none of this name.
func (s *Server) State(name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.find(name); i != nil {
		return cmp.Or(i.State, "started")
	}
	return ""
}

type question struct {
	Query     string `json:"query"`
	Variables struct {
		ID     string `json:"id"`
		Team   string `json:"team"`
		State  string `json:"state"`
		Label  string `json:"label"`
		Filter struct {
			Labels struct {
				Some struct {
					Name struct {
						Is string `json:"eqIgnoreCase"`
					} `json:"name"`
				} `json:"some"`
			} `json:"labels"`
		} `json:"filter"`
	} `json:"variables"`
}

// field is the first one that is asked for, such as "viewer" or "issueUpdate".
func (q question) field() string {
	_, inside, _ := strings.Cut(q.Query, "{")
	inside = strings.TrimSpace(inside)
	if end := strings.IndexAny(inside, " ({\n"); end >= 0 {
		return inside[:end]
	}
	return inside
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	var q question
	if err := json.UnmarshalRead(r.Body, &q, jsonopt.Read); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	field := q.field()
	s.asked = append(s.asked, field)
	how := cmp.Or(s.refusals[""], s.refusals[field])
	if r.Header.Get("Authorization") != Key {
		how = WrongKey
	}
	if how == (Refusal{}) {
		var data any
		if data, how = s.answer(field, q); how == (Refusal{}) {
			httpjson.Write(w, http.StatusOK, map[string]any{"data": data})
			return
		}
	}
	refuse(w, how)
}

func refuse(w http.ResponseWriter, how Refusal) {
	if how.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(how.RetryAfter))
	}
	if how.Type == "" {
		http.Error(w, "upstream connect error", how.Status)
		return
	}
	httpjson.Write(w, how.Status, map[string]any{"errors": []map[string]any{{
		"message": "It is refused", "extensions": map[string]string{"type": how.Type, "code": how.Code},
	}}})
}

// answer returns the data for a question.
func (s *Server) answer(field string, q question) (any, Refusal) {
	vars := q.Variables
	switch field {
	case "viewer":
		return map[string]any{"viewer": s.viewer()}, Refusal{}
	case "teams":
		return s.open(vars.Team, vars.Filter.Labels.Some.Name.Is), Refusal{}
	case "issueLabels":
		found := []map[string]any{}
		for _, i := range s.issues {
			if i.has(vars.Label) {
				found = append(found, map[string]any{"team": map[string]string{"key": i.team()}})
			}
		}
		return map[string]any{"issueLabels": nodes(found)}, Refusal{}
	case "issue":
		if i := s.find(vars.ID); i != nil {
			return map[string]any{"issue": s.show(*i)}, Refusal{}
		}
	case "issueUpdate":
		if i := s.find(vars.ID); i != nil {
			i.State, _, _ = strings.Cut(vars.State, "/")
			return map[string]any{"issueUpdate": map[string]any{"success": true}}, Refusal{}
		}
	}
	return nil, noSuchIssue
}

func (s *Server) viewer() any {
	teams := []map[string]string{}
	for key, name := range s.teams {
		teams = append(teams, map[string]string{"key": key, "name": name})
	}
	return map[string]any{"name": Person, "organization": map[string]string{"urlKey": Workspace}, "teams": nodes(teams)}
}

func (i Issue) has(label string) bool {
	return slices.ContainsFunc(i.Labels, func(l Label) bool { return strings.EqualFold(l.Name, label) })
}

// open returns a team, when there is one of this key, and its issues that are not closed. With a
// label these are only the ones that have it.
func (s *Server) open(team, label string) any {
	teams, found := []map[string]string{}, []map[string]any{}
	if name := s.teams[team]; name != "" {
		teams = append(teams, map[string]string{"key": team, "name": name})
	}
	newestFirst := slices.SortedStableFunc(slices.Values(s.issues), func(a, b Issue) int { return b.UpdatedAt.Compare(a.UpdatedAt) })
	for _, i := range newestFirst {
		if i.team() == team && (label == "" || i.has(label)) && !slices.Contains([]string{"completed", "canceled", "duplicate"}, i.State) {
			found = append(found, s.show(i))
		}
	}
	return map[string]any{"teams": nodes(teams), "issues": nodes(found)}
}

// find returns the issue of a name, or of its ID, which is the name in small letters.
func (s *Server) find(name string) *Issue {
	at := slices.IndexFunc(s.issues, func(i Issue) bool { return strings.EqualFold(i.Name, name) })
	if at < 0 {
		return nil
	}
	return &s.issues[at]
}

func (s *Server) show(i Issue) map[string]any {
	comments := []map[string]any{}
	for n, c := range i.Comments {
		// The newest comes first.
		who := "user"
		if c.Outside {
			who = "externalUser"
		}
		comments = slices.Insert(comments, 0, map[string]any{"body": c.Text, "createdAt": time.Date(2026, 12, 1, 0, n, 0, 0, time.UTC), who: by(c.Author)})
	}
	shown := map[string]any{
		"id": strings.ToLower(i.Name), "identifier": i.Name, "previousIdentifiers": i.Formerly, "title": i.Title, "description": i.Text,
		"createdAt": i.CreatedAt, "updatedAt": i.UpdatedAt, "history": i.history(),
		"url":     "https://linear.app/" + Workspace + "/issue/" + i.Name + "/words",
		"creator": by(i.Author), "botActor": nil, "assignee": nil, "state": map[string]string{"type": cmp.Or(i.State, "started")},
		"comments": nodes(comments),
		// A team can have several states for what is done. The first of them is not the first in the list.
		"team": map[string]any{"key": i.team(), "name": s.teams[i.team()], "states": nodes([]map[string]any{
			{"id": "released/" + i.team(), "position": 5.5}, {"id": "completed/" + i.team(), "position": 4},
		})},
	}
	if i.Author == "" {
		shown["botActor"] = map[string]string{"name": "Sentry"}
	}
	if i.Mine || i.Taken {
		shown["assignee"] = map[string]bool{"isMe": i.Mine}
	}
	return shown
}

// history is what has changed since the beginning.
func (i Issue) history() any {
	changes := []map[string]any{}
	add := func(e Edit, more map[string]any) {
		more["createdAt"], more["updatedAt"], more["actor"] = e.At, e.At, by(e.By)
		changes = append(changes, more)
	}
	for _, l := range i.Labels {
		if !l.At.IsZero() {
			add(l.Edit, map[string]any{"addedLabels": []map[string]string{{"name": l.Name}}})
		}
	}
	for _, e := range i.Edits {
		add(e, map[string]any{"updatedDescription": true})
	}
	return map[string]any{"pageInfo": map[string]bool{"hasNextPage": false}, "nodes": changes}
}

func by(name string) any {
	if name == "" {
		return nil
	}
	return map[string]string{"displayName": name}
}

func nodes(all any) any { return map[string]any{"nodes": all} }
