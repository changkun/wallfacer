// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package servertest runs the server of a team in memory, for the tests of the computers
// that join it.
package servertest

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"latere.ai/x/pkg/otel"

	"latere.ai/x/wallfacer/internal/coordinator"
	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/server"
	"latere.ai/x/wallfacer/internal/server/boards"
	"latere.ai/x/wallfacer/internal/server/directory"
	"latere.ai/x/wallfacer/internal/server/tables"
	"latere.ai/x/wallfacer/internal/signin"
	"latere.ai/x/wallfacer/internal/teamboard"
)

// A Team is an organization at a server of its own. Its first member is its owner.
type Team struct {
	URL string

	t      testing.TB
	dir    *directory.Directory
	boards *boards.Boards
	org    string // its address at the server
	owner  string // the ID of the person
	down   *atomic.Bool
}

// New starts a server with an organization that Ada has made.
func New(t testing.TB) (team *Team, ada Member) {
	t.Helper()
	front := httptest.NewUnstartedServer(nil)
	team = &Team{t: t, URL: "http://" + front.Listener.Addr().String(), down: new(atomic.Bool)}
	store := tables.NewMemory()
	team.dir = directory.New(store)
	team.boards = boards.New(store, team.dir)
	s, err := server.New(t.Context(), team.dir, team.boards, nil, team.URL)
	team.ok(err)
	mux := http.NewServeMux()
	s.Mount(mux)
	connected := coordinator.NewRegistry()
	coord := coordinator.NewCoordinator(connected)
	coord.SetCommentService(coordinator.NewCommentService(coordinator.NewMemCommentStore(), connected))
	mux.Handle("GET "+coordinator.Path, s.Connect(coord, http.NotFoundHandler()))
	var serving sync.WaitGroup
	front.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serving.Add(1)
		defer serving.Done()
		if team.down.Load() {
			http.Error(w, "bad gateway", http.StatusBadGateway)
			return
		}
		mux.ServeHTTP(w, r)
	})
	front.Start()
	t.Cleanup(func() {
		front.Close()
		serving.Wait() // Close does not wait for the computers that are connected
	})

	return team.arrive("Ada").Founds("Acme")
}

// Founds has a person make another organization at the server, and returns both as they are
// there.
func (m Member) Founds(name string) (*Team, Member) {
	m.team.t.Helper()
	o, err := m.team.dir.CreateOrganization(m.team.t.Context(), m.ID, name)
	m.team.ok(err)
	team := *m.team
	team.org, team.owner = o.Slug, m.ID
	m.team = &team
	return &team, m
}

func (team *Team) ok(err error) {
	team.t.Helper()
	if err != nil {
		team.t.Fatal(err)
	}
}

// Down has the server answer no request until it is up again. Who is connected stays so.
func (team *Team) Down(down bool) { team.down.Store(down) }

// A Member is a person of the team in a browser.
type Member struct {
	ID, Name string

	team    *Team
	session string
}

func (team *Team) arrive(name string) Member {
	team.t.Helper()
	ctx := team.t.Context()
	session, err := team.dir.SignIn(ctx, "company", signin.Identity{Issuer: "https://company.example.com", Subject: name, Name: name})
	team.ok(err)
	p, err := team.dir.Session(ctx, session)
	team.ok(err)
	return Member{ID: p.ID, Name: name, team: team, session: session}
}

// Add has another person join the organization.
func (team *Team) Add(name string) Member {
	team.t.Helper()
	m := team.arrive(name)
	_, link, err := team.dir.Invite(team.t.Context(), team.owner, team.org)
	team.ok(err)
	_, err = team.dir.Accept(team.t.Context(), m.ID, link)
	team.ok(err)
	return m
}

// Remove has a member leave the organization.
func (team *Team) Remove(m Member) {
	team.t.Helper()
	team.ok(team.dir.RemoveMember(team.t.Context(), team.owner, team.org, m.ID))
}

// A Computer is one that a member has joined with.
type Computer struct {
	Token   string
	Account joining.Account

	caller boards.Caller
}

// Computer has a computer of the member join.
func (m Member) Computer() Computer {
	m.team.t.Helper()
	ctx := m.team.t.Context()
	code, wait, err := m.team.dir.AskToJoin(ctx, "computer of "+m.Name)
	m.team.ok(err)
	m.Confirms(code)
	token, e, err := m.team.dir.FetchToken(ctx, wait)
	m.team.ok(err)
	return Computer{
		Token:   token,
		Account: joining.Account{ID: e.ID, Computer: e.Name, PersonID: m.ID, Person: m.Name, Organization: e.Org.Name, OrganizationID: e.Org.ID},
		caller:  boards.Caller{Org: e.Org.ID, Person: m.ID, Computer: e.ID},
	}
}

// Confirms lets a computer that shows a code join the organization in the name of the member.
func (m Member) Confirms(code string) {
	m.team.t.Helper()
	m.team.ok(m.team.dir.Confirm(m.team.t.Context(), m.ID, m.team.org, code))
}

// Share has a computer share a board, which the persons of the others see as well, and
// returns its ID. There is no repository for it, and so no key that could be found.
func (team *Team) Share(name string, by Computer, with ...Computer) (id string) {
	team.t.Helper()
	const repository, key = "example.com/acme/app", "0123456789012345678901234567890123456789"
	id = uuid.NewString()
	team.ok(team.boards.Share(team.t.Context(), by.caller, teamboard.NewBoard{ID: id, Name: name, Keys: map[string]string{repository: key}}))
	for _, c := range with {
		_, err := team.boards.Show(team.t.Context(), c.caller, teamboard.Found{Keys: map[string]map[string]string{repository: {id: key}}})
		team.ok(err)
	}
	return id
}

// Ask makes a request about the organization in the browser of the member, such as "GET"
// and "/boards", and reads the answer into one that is not nil. It returns the status.
func (m Member) Ask(method, path string, body, into any) int {
	t := m.team.t
	t.Helper()
	var text []byte
	if body != nil {
		var err error
		text, err = json.Marshal(body, jsonopt.Write)
		m.team.ok(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, m.team.URL+"/api/o/"+m.team.org+path, bytes.NewReader(text))
	m.team.ok(err)
	req.AddCookie(&http.Cookie{Name: "wallfacer_session", Value: m.session})
	resp, err := otel.HTTPClient().Do(req)
	m.team.ok(err)
	defer func() { _ = resp.Body.Close() }()
	answer, err := io.ReadAll(resp.Body)
	m.team.ok(err)
	if into != nil && resp.StatusCode < http.StatusMultipleChoices {
		m.team.ok(json.Unmarshal(answer, into, jsonopt.Read))
	}
	return resp.StatusCode
}
