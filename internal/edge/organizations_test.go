// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/coordinator"
	joining "latere.ai/x/wallfacer/internal/joining/client"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/server/servertest"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
	"latere.ai/x/wallfacer/internal/workspace"
)

// join keeps a server under the id that it gave the computer. The token is t- and that id.
func join(t *testing.T, kept joining.Kept, server joining.Server, id string) joining.Membership {
	t.Helper()
	m, err := kept.Save(t.Context(), joining.Membership{Server: server, ID: id, Computer: "laptop", PersonID: "p-1", Person: "Ada", Organization: "Acme " + id}, "t-"+id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// leave has a computer leave all organizations. Their servers need not be there.
func leave(t *testing.T, kept joining.Kept) {
	t.Helper()
	all, err := kept.Memberships()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range all {
		err := kept.Leave(t.Context(), m)
		if _, ok := errors.AsType[*joining.Untold](err); err != nil && !ok {
			t.Fatal(err)
		}
	}
}

func readAs[T any](t *testing.T, answer *httptest.ResponseRecorder, status int) (into T) {
	t.Helper()
	if answer.Code != status {
		t.Fatalf("the answer is %d %s, want %d", answer.Code, answer.Body, status)
	}
	if err := json.Unmarshal(answer.Body.Bytes(), &into, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	return into
}

func (s *workspaceServer) organizations() organizationsHere {
	s.t.Helper()
	return readAs[organizationsHere](s.t, s.ask(http.MethodGet, "/api/organizations"), http.StatusOK)
}

// becomes waits until the organizations are in these states, in the order in which they were
// joined.
func (s *workspaceServer) becomes(states ...connectionState) organizationsHere {
	s.t.Helper()
	var here organizationsHere
	waittest.For(s.t, 15*time.Second, func() bool {
		here = s.organizations()
		return slices.EqualFunc(here.Organizations, states, func(o organizationHere, state connectionState) bool { return o.State == state })
	})
	return here
}

// joins has the computer join over its page, which a member confirms at the server.
func (s *workspaceServer) joins(team *servertest.Team, as servertest.Member) organizationsHere {
	s.t.Helper()
	before := len(s.organizations().Organizations)
	now := readAs[organizationsHere](s.t, s.send(http.MethodPost, "/api/organizations", `{"server":"`+team.URL+`/"}`), http.StatusAccepted).Joining
	if now == nil || now.Server != team.URL || !strings.HasSuffix(now.Page, "/connect?code="+now.Code) || now.Exposed || !now.Until.After(time.Now()) {
		s.t.Fatalf("this computer joins with %+v", now)
	}
	as.Confirms(now.Code)
	var here organizationsHere
	waittest.For(s.t, 15*time.Second, func() bool {
		here = s.organizations()
		return len(here.Organizations) > before && here.Joining == nil
	})
	return here
}

// belongs returns to whom the workspaces belong.
func (s *workspaceServer) belongs() map[string]string {
	s.t.Helper()
	list := readAs[struct {
		Workspaces []struct{ ID, Name, Organization string }
	}](s.t, s.ask(http.MethodGet, "/api/workspaces"), http.StatusOK)
	to := map[string]string{}
	for _, ws := range list.Workspaces {
		to[ws.ID] = ws.Organization
	}
	return to
}

func (s *workspaceServer) leaves(id string) {
	s.t.Helper()
	if left := readAs[organizationLeft](s.t, s.ask(http.MethodDelete, "/api/organizations/"+url.PathEscape(id)), http.StatusOK); !left.Told {
		s.t.Error("the server does not know that this computer has left")
	}
}

// What was there before belongs to the organization that is joined first. With two, somebody
// has to say it of a new workspace. One whose organization was left waits for it.
func TestOrganizations_JoinAndLeave(t *testing.T) {
	acme, ada := servertest.New(t)
	chess, kim := servertest.New(t)
	s := newWorkspaceServer(t)
	s.add("app", store.TaskStatusBacklog)
	s.start()
	if here := s.organizations(); !here.On || len(here.Organizations) > 0 || here.Joining != nil || here.Comments != "" || here.Computer == "" {
		t.Errorf("before the first one there is %+v", here)
	}
	if to := s.belongs()["app"]; to != "" {
		t.Errorf("the workspace belongs to %q", to)
	}

	s.joins(acme, ada)
	first := s.becomes(connectionStands).Organizations[0]
	if first.Name != "Acme" || first.Server != acme.URL || first.Person != "Ada" || first.PersonID != ada.ID || first.Computer != s.organizations().Computer {
		t.Errorf("the first is %+v", first)
	}
	if to := s.belongs()["app"]; to != first.ID {
		t.Errorf("the workspace belongs to %q, want %q", to, first.ID)
	}
	s.joins(chess, kim)
	second := s.becomes(connectionStands, connectionStands).Organizations[1]

	type made struct{ ID, Organization string }
	makes := func(more string, status int) made {
		t.Helper()
		folder, err := json.Marshal(t.TempDir(), jsonopt.Write)
		if err != nil {
			t.Fatal(err)
		}
		return readAs[struct{ Workspace made }](t, s.send(http.MethodPost, "/api/workspaces/open", `{"path":`+string(folder)+more+`}`), status).Workspace
	}
	makes("", http.StatusConflict)
	makes(`,"organization":"https://nowhere.example.com/1"`, http.StatusUnprocessableEntity)
	mine, theirs := makes(`,"organization":""`, http.StatusOK), makes(`,"organization":"`+second.ID+`"`, http.StatusOK)
	if mine.Organization != "" || theirs.Organization != second.ID {
		t.Errorf("the new ones belong to %q and %q", mine.Organization, theirs.Organization)
	}
	wantBelongs := func(when, app string) {
		t.Helper()
		to := s.belongs()
		if to["app"] != app || to[mine.ID] != "" || to[theirs.ID] != second.ID {
			t.Errorf("%s the workspaces belong to %v", when, to)
		}
	}
	wantBelongs("with two", first.ID)

	s.leaves(first.ID)
	s.becomes(connectionStands)
	wantBelongs("after the first was left", "")
	s.leaves(first.ID) // once more, from another window
	s.joins(acme, ada)
	s.becomes(connectionStands, connectionStands)
	wantBelongs("after it was joined again", first.ID)
}

// Two can be joined from a terminal before the server starts. What was there is of the first.
func TestOrganizations_TwoAtTheStart(t *testing.T) {
	s := newWorkspaceServer(t)
	s.add("app", store.TaskStatusBacklog)
	first, _ := teamServer(t)
	second, _ := teamServer(t)
	key := join(t, s.kept(), first, "e-1").Key()
	join(t, s.kept(), second, "e-2")
	s.start()
	if to := s.belongs()["app"]; to != key {
		t.Errorf("the workspace belongs to %q, want %q", to, key)
	}
}

// Whoever joins is told what is wrong with the address, and why the server did not let them in.
func TestOrganizations_JoiningFails(t *testing.T) {
	s := newWorkspaceServer(t)
	s.start()
	joins := func(address string) *httptest.ResponseRecorder {
		t.Helper()
		return s.send(http.MethodPost, "/api/organizations", `{"server":"`+address+`"}`)
	}
	answers := func(serve func(w http.ResponseWriter, path string)) string {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			serve(w, r.URL.Path)
		}))
		t.Cleanup(server.Close)
		return server.URL
	}
	refuses := func(status int, code string) string {
		return answers(func(w http.ResponseWriter, _ string) {
			w.WriteHeader(status)
			_, _ = fmt.Fprintf(w, `{"error":{"code":%q,"message":"Too many computers wait."}}`, code)
		})
	}
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	for _, tc := range []struct {
		address string
		status  int
		says    string
	}{
		{"wallfacer", http.StatusUnprocessableEntity, "server_address_invalid"},
		{gone.URL, http.StatusBadGateway, "server_unreachable"},
		{refuses(http.StatusNotFound, "unknown_endpoint"), http.StatusConflict, "server_without_sign_in"},
		{refuses(http.StatusTooManyRequests, "join_limited"), http.StatusTooManyRequests, "Too many computers wait."},
		{refuses(http.StatusInternalServerError, "internal"), http.StatusBadGateway, "server_unreachable"},
	} {
		wantResponse(t, joins(tc.address), tc.status, tc.says)
	}

	// The code of this one works for a second, or is refused once it is confirmed.
	var url string
	var refused atomic.Bool
	url = answers(func(w http.ResponseWriter, path string) {
		switch {
		case path == "/api/edge/join":
			_, _ = fmt.Fprintf(w, `{"code":"AB-12","address":%q,"secret":"s","seconds":1}`, url+"/connect?code=AB-12")
		case refused.Load():
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"not_a_member","message":"Ada has left."}}`))
		default:
			_, _ = w.Write([]byte(`{}`))
		}
	})
	fails := func(want string) {
		t.Helper()
		wantResponse(t, joins(url), http.StatusAccepted, `"code":"AB-12"`)
		waittest.For(t, 10*time.Second, func() bool { return s.organizations().Joining.Failure != "" })
		if now := s.organizations().Joining; now.Failure != want {
			t.Errorf("the person is told %q, want %q", now.Failure, want)
		}
	}
	fails("Nobody confirmed the code in time.")
	refused.Store(true)
	fails("Ada has left.")
	wantResponse(t, s.ask(http.MethodDelete, "/api/organizations/joining"), http.StatusOK, `"organizations":[]`)
	if now := s.organizations().Joining; now != nil {
		t.Errorf("there is still %+v", now)
	}
}

// Whoever gives up is not joined by a confirmation that comes later.
func TestOrganizations_GiveUp(t *testing.T) {
	acme, ada := servertest.New(t)
	club, kim := servertest.New(t)
	s := newWorkspaceServer(t)
	s.start()
	begin := func(team *servertest.Team) joiningNow {
		t.Helper()
		return *readAs[organizationsHere](t, s.send(http.MethodPost, "/api/organizations", `{"server":"`+team.URL+`"}`), http.StatusAccepted).Joining
	}
	first, second := begin(acme), begin(acme)
	if now := s.organizations().Joining; now == nil || now.Code != second.Code {
		t.Errorf("the page shows %+v, want the code %s", now, second.Code)
	}
	s.ask(http.MethodDelete, "/api/organizations/joining")
	ada.Confirms(first.Code)
	ada.Confirms(second.Code)
	// This one is asked about later than those before.
	kim.Confirms(begin(club).Code)
	if here := s.becomes(connectionStands); here.Organizations[0].Server != club.URL {
		t.Errorf("this computer has joined %+v", here.Organizations)
	}
}

// The switch is for all organizations, and is the same after a restart.
func TestOrganizations_Switch(t *testing.T) {
	acme, ada := servertest.New(t)
	s, _ := inTeam(t, acme, ada, testrepo.New(t, "a.md", "A"))
	s.becomes(connectionStands)
	wantResponse(t, s.send(http.MethodPut, "/api/organizations", `{"on":false}`), http.StatusOK, `"state":"off"`)
	if comment(t, s, "app", "only mine") {
		t.Error("a comment goes to the server although the person has switched it off")
	}
	wantResponse(t, s.ask(http.MethodGet, "/api/team/boards"), http.StatusOK, `{"boards":[]}`)
	s.sc.Shutdown()
	s.start()
	s.becomes(connectionOff)
	wantResponse(t, s.send(http.MethodPut, "/api/organizations", `{"on":true}`), http.StatusOK, `"on":true`)
	s.becomes(connectionStands)

	file := filepath.Join(s.configDir, "coordination-opt-in")
	if err := errors.Join(os.Remove(file), os.Mkdir(file, 0o700)); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, s.send(http.MethodPut, "/api/organizations", `{"on":false}`), http.StatusInternalServerError, "servers_not_switched")
	s.becomes(connectionStands)
}

func TestOptIn_BeforeAnybodyHasChosen(t *testing.T) {
	for configured, want := range map[string]bool{"": true, "1": true, "on": true, "0": false, "false": false, "FALSE": false, "no": false, "off": false} {
		var on optIn
		on.load(filepath.Join(t.TempDir(), "coordination-opt-in"), configured)
		if on.is() != want {
			t.Errorf("with %q it is %v", configured, on.is())
		}
	}
}

// What is kept of an organization can be damaged.
func TestOrganizations_WithoutWhatIsKept(t *testing.T) {
	server, _ := teamServer(t)
	s := newWorkspaceServer(t)
	join(t, s.kept(), server, "e-1")
	file := filepath.Join(s.configDir, "server.json")
	kept, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	s.start()
	s.becomes(connectionStands)
	writeFile(t, file, "{")
	time.Sleep(lookEvery + time.Second) // in which it is read again
	s.becomes(connectionStands)
	s.sc.Shutdown()
	s.start()
	if here := s.organizations(); len(here.Organizations) > 0 {
		t.Errorf("without the file there is %+v", here)
	}
	s.sc.Shutdown()

	writeFile(t, file, string(kept))
	secrets, err := filepath.Glob(filepath.Join(s.configDir, "server-*.secret"))
	if err != nil || len(secrets) != 1 {
		t.Fatalf("the token is in %v, %v", secrets, err)
	}
	if err := os.Remove(secrets[0]); err != nil {
		t.Fatal(err)
	}
	s.start()
	s.becomes(connectionSignedOut)
}

// A server that has forgotten this computer is named, instead of being tried for ever.
func TestOrganizations_Refused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
	t.Cleanup(server.Close)
	s := newWorkspaceServer(t)
	join(t, s.kept(), joining.Server(server.URL), "e-1")
	s.start()
	s.becomes(connectionRefused)
}

// Each server hears of the repositories and the tasks in the workspaces of its organization,
// and of nothing else.
func TestOrganizations_EachHearsOfItsOwn(t *testing.T) {
	acme, atAcme := teamServer(t)
	chess, atChess := teamServer(t)
	s := newWorkspaceServer(t)
	for i, id := range []string{"app", "club", "diary"} {
		folder, _ := s.add(id, store.TaskStatusWaiting)
		testrepo.Init(t, folder)
		testrepo.AtHost(t, folder, "git@example.com:acme/"+id+".git", true)
		s.list[i].Shown = true
	}
	s.list[0].Organization = join(t, s.kept(), acme, "e-1").Key()
	s.list[1].Organization = join(t, s.kept(), chess, "e-2").Key()
	s.list[2].Organization = workspace.Personal
	s.start()
	hears := func(at seat, repositories ...string) {
		t.Helper()
		for heard := false; !heard; {
			heard = slices.Equal(arrives(t, at.reads), repositories)
		}
	}
	hears(atAcme, "example.com/acme/app")
	hears(atChess, "example.com/acme/club")
	for id, at := range map[string]seat{"app": atAcme, "club": atChess} {
		if w := arrives(t, at.shown); w.Workspace != id || !w.Shown {
			t.Errorf("the server of %s gets %+v", id, w)
		}
	}

	// Whoever gives a workspace to another organization shows it to nobody there yet.
	club := s.organizations().Organizations[1].ID
	wantResponse(t, s.send(http.MethodPut, "/api/workspaces/app", `{"organization":"`+club+`"}`), http.StatusOK, `"shown":false`)
	if w := arrives(t, atAcme.shown); w.Workspace != "app" || w.Shown {
		t.Errorf("the first organization gets %+v", w)
	}
	hears(atAcme)
	hears(atChess, "example.com/acme/app", "example.com/acme/club")

	s.ask(http.MethodDelete, "/api/organizations/"+url.PathEscape(club))
	s.becomes(connectionStands)
	wantResponse(t, s.send(http.MethodPut, "/api/workspaces/club", `{"name":"Knights"}`), http.StatusOK, `"organization":""`)
	wantResponse(t, s.send(http.MethodPut, "/api/workspaces/diary", `{"organization":"`+s.organizations().Organizations[0].ID+`","shown":true}`), http.StatusOK, `"shown":true`)
	if w := arrives(t, atAcme.shown); w.Workspace != "diary" || !w.Shown {
		t.Errorf("the first organization gets %+v", w)
	}
	hears(atAcme, "example.com/acme/diary")
	if n := len(atChess.shown); n > 0 {
		t.Errorf("the organization that was left gets %+v", arrives(t, atChess.shown))
	}
}

// Two organizations at one server have the same repository. What the members of one say about
// a spec is in no workspace of the other.
func TestOrganizations_CommentsStayApart(t *testing.T) {
	acme, ada := servertest.New(t)
	bob := acme.Add("Bob")
	club, adaThere := ada.Founds("Chess club")
	host := testrepo.New(t, "a.md", "A")
	his, _ := inTeam(t, acme, bob, host)

	hers := newWorkspaceServer(t)
	for i, m := range []servertest.Member{ada, adaThere} {
		folder, _ := hers.add([]string{"app", "club"}[i], store.TaskStatusBacklog)
		testrepo.Init(t, folder)
		testrepo.Behind(t, folder, commentedAt, host, testrepo.Write)
		c := m.Computer()
		kept, err := hers.kept().Save(t.Context(), joining.Membership{Server: joining.Server(acme.URL), Account: c.Account}, c.Token)
		if err != nil {
			t.Fatal(err)
		}
		hers.list[i].Organization = kept.Key()
	}
	hers.start()
	if here := hers.becomes(connectionStands, connectionStands); here.Organizations[1].Name != "Chess club" || here.Organizations[1].Server != club.URL {
		t.Errorf("the second is %+v", here.Organizations[1])
	}
	saysIn(t, hers, "club", "for the club")
	saysIn(t, hers, "app", "for all")
	waittest.For(t, 15*time.Second, func() bool { return slices.Contains(commentsOf(t, his), "for all") })
	for ws, want := range map[string]string{"app": "for all", "club": "for the club"} {
		if got := commentsIn(t, hers, ws); !slices.Equal(got, []string{want}) {
			t.Errorf("%s has %q, want %q", ws, got, want)
		}
	}
	if got := commentsOf(t, his); !slices.Equal(got, []string{"for all"}) {
		t.Errorf("Bob reads %q", got)
	}
}

// Of two workspaces the server gets the one that is shown to its organization, after a
// start in which nobody has opened either, and only its tasks take what is said there.
func TestTeam_SeesWhatIsShownToIt(t *testing.T) {
	server, at := teamServer(t)
	s := newWorkspaceServer(t)
	_, own := s.add("first", store.TaskStatusWaiting)
	_, seen := s.add("second", store.TaskStatusWaiting)
	key := join(t, s.kept(), server, "e-1").Key()
	s.list[0].Organization, s.list[0].Shown = "https://another.example.com/e-1", true
	s.list[1].Organization, s.list[1].Shown = key, true
	s.start()
	if w := arrives(t, at.shown); w.Workspace != "second" || !w.Shown || len(w.Tasks) != 1 || w.Tasks[0].Status != "waiting" {
		t.Errorf("the server gets %+v", w)
	}

	computer := arrives(t, at.reach)
	for _, r := range []coordinator.TaskRemark{
		{ID: "0190a7f0-0000-7000-8000-000000000001", Workspace: "first", Task: path.Base(own), Person: "p-2", Name: "Bob", Text: "Hello"},
		{ID: "0190a7f0-0000-7000-8000-000000000002", Workspace: "second", Task: path.Base(seen), Person: "p-2", Name: "Bob", Text: "Hello"},
	} {
		r.Type = coordinator.FrameRemark
		if err := computer.Send(r); err != nil {
			t.Fatal(err)
		}
		if got, want := arrives(t, at.took), (coordinator.RemarkTaken{Type: coordinator.FrameRemarkTaken, ID: r.ID, Taken: r.Workspace == "second"}); got != want {
			t.Errorf("the computer answers %+v, want %+v", got, want)
		}
	}
	if w := arrives(t, at.shown); len(w.Tasks) != 1 || len(w.Tasks[0].Remarks) != 1 || w.Tasks[0].Remarks[0].Name != "Bob" {
		t.Errorf("the server gets %+v", w)
	}

	if w := s.ask(http.MethodDelete, "/api/workspaces/second"); w.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if w := arrives(t, at.shown); w.Workspace != "second" || w.Shown {
		t.Errorf("the server gets %+v", w)
	}
}

// A computer asks its server how the organization ships, unless its person has switched
// the connection to it off.
func TestTeam_AsksHowTheOrganizationShips(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/edge/shipping" || r.Header.Get("Authorization") != "Bearer t-e-1" {
			w.WriteHeader(http.StatusTeapot)
			return
		}
		_, _ = w.Write([]byte(`{"shipping":{"land":"pull","check":"","release":"none","command":""}}`))
	}))
	t.Cleanup(server.Close)
	s := newWorkspaceServer(t)
	s.add("app", store.TaskStatusWaiting)
	s.list[0].Organization, s.list[0].Shown = join(t, s.kept(), joining.Server(server.URL), "e-1").Key(), true
	s.start()
	for _, on := range []bool{false, true} {
		wantResponse(t, s.send(http.MethodPut, "/api/organizations", fmt.Sprintf(`{"on":%v}`, on)), http.StatusOK, "")
		if answer := s.ask(http.MethodGet, "/api/o/local/w/app/shipping/proposals").Body.String(); strings.Contains(answer, `"reasons":["organization"]`) != on {
			t.Errorf("connected %v: %s", on, answer)
		}
	}
}
