// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/google/googletest"
	"latere.ai/x/wallfacer/internal/calendar/mac"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/schedule"
)

const calendarFile = "BEGIN:VCALENDAR\nX-WR-CALNAME:Work\nBEGIN:VEVENT\nUID:1\nDTSTART:20261225T090000Z\nSUMMARY:Standup\nEND:VEVENT\nEND:VCALENDAR\n"

// A calendarConsole is a console that shows the calendars of a computer.
type calendarConsole struct {
	*httptest.Server
	dir      string // of the settings
	google   *googletest.Server
	accounts *calendar.Accounts
}

func newCalendarConsole(t *testing.T, run mac.Runner) *calendarConsole {
	t.Helper()
	e := edgeOver(t, t.TempDir())
	c := &calendarConsole{dir: t.TempDir(), google: googletest.New(t)}
	envFile := filepath.Join(c.dir, ".env")
	writeFile(t, envFile, "")
	e.calendars = newConnectedCalendars(filepath.Join(c.dir, "calendars"), func(name string) calendar.Keeper {
		return envconfig.Secret{EnvFile: envFile, Name: name}
	}, c.google.Service, run)
	c.accounts = e.calendars.accounts
	e.agenda.book = calendar.NewBook(filepath.Join(c.dir, "calendars"), c.accounts)
	c.Server = httptest.NewServer(routes(e))
	t.Cleanup(c.Close)
	t.Cleanup(c.accounts.Cancel)
	return c
}

// ask sends a request and returns what is answered.
func (c *calendarConsole) ask(t *testing.T, method, path string, body any) (status int, answer string) {
	t.Helper()
	raw, err := json.Marshal(body, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, c.URL+"/api/calendars"+path, strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close() //nolint:errcheck // the answer was read
	got, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, string(got)
}

// settings sends a request that has to work, and returns what the console shows then.
func (c *calendarConsole) settings(t *testing.T, method, path string, body any) calendarSettings {
	t.Helper()
	status, answer := c.ask(t, method, path, body)
	if status != http.StatusOK {
		t.Fatalf("%s %s: %d %s", method, path, status, answer)
	}
	var s calendarSettings
	if err := json.Unmarshal([]byte(answer), &s, jsonopt.Read); err != nil {
		t.Fatalf("%v: %s", err, answer)
	}
	return s
}

// wantRefusal sends a request that is answered with a failure.
func (c *calendarConsole) wantRefusal(t *testing.T, method, path string, body any, status int, code string) string {
	t.Helper()
	got, answer := c.ask(t, method, path, body)
	if got != status || !strings.Contains(answer, `"`+code+`"`) {
		t.Errorf("%s %s: got %d %s, want %d %s", method, path, got, answer, status, code)
	}
	return answer
}

func TestCalendars_AnAddress(t *testing.T) {
	t.Parallel()
	const secret = "private-0123456789"
	status, body := http.StatusOK, calendarFile
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/"+secret {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	}))
	t.Cleanup(service.Close)
	c := newCalendarConsole(t, nil)
	if s := c.settings(t, http.MethodGet, "", nil); s.Accounts == nil || len(s.Accounts) != 0 || s.Mac || s.Connecting != nil || s.Google.ClientID != "" {
		t.Errorf("got %+v before anything is connected", s)
	}

	address := func(a string) map[string]string { return map[string]string{"address": a} }
	s := c.settings(t, http.MethodPost, "/addresses", map[string]string{"address": service.URL + "/" + secret, "name": "My work"})
	if len(s.Accounts) != 1 || s.Accounts[0].Name != "My work" || s.Accounts[0].Of != "127.0.0.1" || s.Accounts[0].Calendars[0].Name != "Work" {
		t.Fatalf("got %+v", s.Accounts)
	}
	for _, a := range []struct {
		address string
		status  int
		code    string
	}{
		{"http://calendar.example.com/" + secret, http.StatusUnprocessableEntity, "calendar_address_invalid"},
		{"https://10.0.0.7/" + secret, http.StatusUnprocessableEntity, "calendar_local_network"},
		{service.URL + "/other-" + secret, http.StatusUnprocessableEntity, "calendar_refused"},
		{service.URL + "/" + secret, http.StatusConflict, "calendar_connected"},
	} {
		if answer := c.wantRefusal(t, http.MethodPost, "/addresses", address(a.address), a.status, a.code); strings.Contains(answer, secret) {
			t.Errorf("the answer has the address: %s", answer)
		}
	}
	body = "<html>"
	c.wantRefusal(t, http.MethodPost, "/addresses", address(service.URL+"/"+secret+"?a"), http.StatusUnprocessableEntity, "calendar_no_file")
	status = http.StatusTooManyRequests
	c.wantRefusal(t, http.MethodPost, "/addresses", address(service.URL+"/"+secret+"?a"), http.StatusTooManyRequests, "calendar_limited")
	status = http.StatusBadGateway
	c.wantRefusal(t, http.MethodPost, "/addresses", address(service.URL+"/"+secret+"?a"), http.StatusBadGateway, "calendar_unreachable")

	if s = c.settings(t, http.MethodPost, "/reload", nil); s.Accounts[0].Problem == nil || s.Accounts[0].Problem.Code != calendar.Unreachable {
		t.Errorf("got %+v after the service has a fault", s.Accounts[0])
	}
	path, one := "/accounts/"+s.Accounts[0].ID, s.Accounts[0].Calendars[0].ID
	if s = c.settings(t, http.MethodPatch, path, map[string]any{"hidden": map[string]bool{one: true}}); !s.Accounts[0].Calendars[0].Hidden || s.Accounts[0].Name != "My work" {
		t.Errorf("got %+v after the calendar was hidden", s.Accounts[0])
	}
	if s = c.settings(t, http.MethodPatch, path, map[string]any{"name": "Team"}); !s.Accounts[0].Calendars[0].Hidden || s.Accounts[0].Name != "Team" {
		t.Errorf("got %+v after it has another name", s.Accounts[0])
	}
	if _, answer := c.ask(t, http.MethodGet, "", nil); strings.Contains(answer, secret) {
		t.Errorf("the address is in the answer: %s", answer)
	}
	if s = c.settings(t, http.MethodDelete, path, nil); len(s.Accounts) != 0 {
		t.Errorf("got %+v after it was removed", s.Accounts)
	}
	c.wantRefusal(t, http.MethodDelete, path, nil, http.StatusNotFound, "calendar_account_not_found")
	c.wantRefusal(t, http.MethodPatch, path, map[string]any{}, http.StatusNotFound, "calendar_account_not_found")
	if left, err := filepath.Glob(filepath.Join(c.dir, "*.secret")); err != nil || len(left) != 0 {
		t.Errorf("secrets are left: %v, %v", left, err)
	}
}

func TestCalendars_Google(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	c.wantRefusal(t, http.MethodPost, "/google", nil, http.StatusConflict, "calendar_no_app")

	app := c.google.App
	if status, answer := c.ask(t, http.MethodPut, "/google/app", app); status != http.StatusOK || strings.Contains(answer, app.ClientSecret) {
		t.Errorf("got %d %s", status, answer)
	}
	if env, err := os.ReadFile(filepath.Join(c.dir, ".env")); err != nil || strings.Contains(string(env), app.ClientSecret) {
		t.Errorf("the secret is in the settings, which agents get: %s, %v", env, err)
	}
	// The console does not know the secret, and does not send it again.
	s := c.settings(t, http.MethodPut, "/google/app", map[string]string{"client_id": " " + app.ClientID + " "})
	if s.Google.ClientID != app.ClientID || !s.Google.HasSecret {
		t.Errorf("got %+v", s.Google)
	}
	// The secret of one app is none of another.
	if s = c.settings(t, http.MethodPut, "/google/app", map[string]string{"client_id": "other"}); s.Google.ClientID != "other" || s.Google.HasSecret {
		t.Errorf("got %+v for another app", s.Google)
	}
	c.settings(t, http.MethodPut, "/google/app", app)

	s = c.settings(t, http.MethodPost, "/google", nil)
	if s.Connecting == nil || s.Connecting.Kind != calendar.KindGoogle || !strings.HasPrefix(s.Connecting.Page, c.google.Service.Authorize+"?") {
		t.Fatalf("got %+v", s.Connecting)
	}
	c.google.Browse(t, s.Connecting.Page)
	waittest.For(t, 10*time.Second, func() bool {
		s = c.settings(t, http.MethodGet, "", nil)
		return s.Connecting == nil
	})
	if len(s.Accounts) != 1 || s.Accounts[0].Of != "ana@example.com" || s.Accounts[0].Kind != calendar.KindGoogle {
		t.Fatalf("got %+v", s.Accounts)
	}

	// The connection goes on without the app in the settings, which another needs.
	if s = c.settings(t, http.MethodPut, "/google/app", map[string]string{}); s.Google.ClientID != "" || s.Google.HasSecret {
		t.Errorf("got %+v", s.Google)
	}
	if s = c.settings(t, http.MethodPost, "/reload", nil); s.Accounts[0].Problem != nil {
		t.Errorf("got %+v", s.Accounts[0].Problem)
	}
	c.settings(t, http.MethodDelete, "/accounts/"+s.Accounts[0].ID, nil)
	if c.google.Connected() != 0 {
		t.Error("Google was not told that the connection has ended")
	}
}

func TestCalendars_GoogleSaysNo(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	c.google.Denies = true
	c.settings(t, http.MethodPut, "/google/app", c.google.App)
	s := c.settings(t, http.MethodPost, "/google", nil)
	c.google.Browse(t, s.Connecting.Page)
	waittest.For(t, 10*time.Second, func() bool {
		s = c.settings(t, http.MethodGet, "", nil)
		return s.Connecting != nil && s.Connecting.Problem == calendar.Denied
	})
	if s = c.settings(t, http.MethodDelete, "/connecting", nil); s.Connecting != nil {
		t.Errorf("got %+v after it was read", s.Connecting)
	}
}

func TestCalendars_OfAMac(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	c.wantRefusal(t, http.MethodPost, "/mac", nil, http.StatusConflict, "calendar_no_mac")

	allowed := make(chan struct{})
	c = newCalendarConsole(t, func(ctx context.Context, command string, _ ...string) ([]byte, error) {
		state := "not_asked"
		select {
		case <-allowed:
			state = "full"
		default:
		}
		switch command {
		case "ask":
			<-ctx.Done()
			return nil, ctx.Err()
		case "calendars":
			return []byte(`{"state":"` + state + `","calendars":[{"id":"1","account":"iCloud","name":"Family"}]}`), nil
		}
		return []byte(`{"state":"` + state + `"}`), nil
	})
	s := c.settings(t, http.MethodGet, "", nil)
	if !s.Mac {
		t.Error("the console does not offer the calendars of the Mac")
	}
	if s = c.settings(t, http.MethodPost, "/mac", nil); s.Connecting == nil || s.Connecting.Kind != calendar.KindMac || s.Connecting.Page != "" {
		t.Fatalf("got %+v while macOS asks", s.Connecting)
	}
	close(allowed)
	waittest.For(t, 10*time.Second, func() bool {
		s = c.settings(t, http.MethodGet, "", nil)
		return s.Connecting == nil
	})
	if len(s.Accounts) != 1 || s.Accounts[0].Kind != calendar.KindMac || s.Accounts[0].Calendars[0].Account != "iCloud" {
		t.Errorf("got %+v", s.Accounts)
	}
}

func TestCalendars_ThatCannotBeReadFromTheDisk(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	writeFile(t, filepath.Join(c.dir, "calendars", "accounts.json"), "[{")
	c.wantRefusal(t, http.MethodGet, "", nil, http.StatusInternalServerError, "calendars_not_read")
	c.wantRefusal(t, http.MethodPost, "/reload", nil, http.StatusInternalServerError, "calendars_not_saved")
}

func TestSchedule_HasTheCalendarsThatAreConnected(t *testing.T) {
	t.Parallel()
	gone := false
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if gone {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		today := time.Now().UTC().Format("20060102")
		_, _ = fmt.Fprint(w, strings.Replace(calendarFile, "20261225", today, 1))
	}))
	t.Cleanup(service.Close)
	c := newCalendarConsole(t, nil)
	c.settings(t, http.MethodPost, "/addresses", map[string]string{"address": service.URL})
	now := time.Now().UTC().Truncate(24 * time.Hour)
	if s := scheduleOf(t, c.Server, now, now.AddDate(0, 0, 1)); len(s.Events) != 1 || s.Events[0].Title != "Standup" || len(s.Calendars) != 2 || s.Problems == nil || len(s.Problems) != 0 {
		t.Errorf("got %+v", s)
	}
	gone = true
	c.settings(t, http.MethodPost, "/reload", nil)
	s := scheduleOf(t, c.Server, now, now.AddDate(0, 0, 1))
	if len(s.Events) != 1 || len(s.Problems) != 1 || s.Problems[0].Code != calendar.Refused || s.Problems[0].Name != "Work" {
		t.Errorf("got %+v when the calendar is gone", s)
	}
}

func TestSchedule_IsSearched(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintf(w, "BEGIN:VCALENDAR\nX-WR-CALNAME:Work\nBEGIN:VEVENT\nUID:1\nDTSTART:%s\nSUMMARY:Review of the export\nLOCATION:Room 12\nATTENDEE;CN=Ada Lovelace:mailto:ada@example.com\nEND:VEVENT\nEND:VCALENDAR\n",
			now.Add(48*time.Hour).Format("20060102T150405Z"))
	}))
	t.Cleanup(service.Close)
	c := newCalendarConsole(t, nil)
	account := c.settings(t, http.MethodPost, "/addresses", map[string]string{"address": service.URL}).Accounts[0]

	soon := now.Add(time.Hour)
	daily := schedule.Daily{At: soon.Format("15:04"), Days: []time.Weekday{0, 1, 2, 3, 4, 5, 6}, Zone: "UTC"}
	ago := soon.AddDate(0, 0, -10)
	for _, e := range []map[string]any{
		{"title": "Dentist", "start": now.AddDate(0, 0, -40), "end": now.AddDate(0, 0, -40).Add(time.Hour)},
		{"title": "Dentist", "place": "Ada street", "start": now.AddDate(0, 3, 0), "end": now.AddDate(0, 3, 0).Add(time.Hour)},
		{"title": "Export at work", "start": now.Add(-time.Hour), "end": now.Add(time.Hour)},
		{"title": "Export of the day", "start": ago, "end": ago.Add(time.Minute), "repeat": daily},
		{"title": "Export of last week", "start": ago, "end": ago.Add(time.Minute), "repeat": daily, "until": soon.AddDate(0, 0, -5)},
		{"title": "Export of another year", "start": now.AddDate(-2, 0, 0), "end": now.AddDate(-2, 0, 0).Add(time.Hour)},
	} {
		if status, code := ask(t, http.MethodPost, c.URL+"/api/schedule/events", e, nil); status != http.StatusCreated {
			t.Fatalf("%v is made with %d %s", e, status, code)
		}
	}

	// find returns the titles with how many days ahead each is.
	find := func(query string) []string {
		t.Helper()
		var found []calendar.Event
		if status, code := ask(t, http.MethodGet, c.URL+"/api/schedule/search?q="+url.QueryEscape(query), nil, &found); status != http.StatusOK || found == nil {
			t.Fatalf("the search for %q answers %d %s: %+v", query, status, code, found)
		}
		all := []string{}
		for _, e := range found {
			all = append(all, fmt.Sprintf("%s %d", e.Title, int(math.Round(e.Start.Sub(now).Hours()/24))))
		}
		return all
	}
	quarter := int(math.Round(now.AddDate(0, 3, 0).Sub(now).Hours() / 24))
	for query, want := range map[string][]string{
		"export":            {"Export at work 0", "Export of the day 0", "Review of the export 2", "Export of last week -5"},
		"dentist":           {fmt.Sprintf("Dentist %d", quarter), "Dentist -40"},
		"ADA":               {"Review of the export 2", fmt.Sprintf("Dentist %d", quarter)},
		"ada@example.com":   {"Review of the export 2"},
		"12 lovelace":       {"Review of the export 2"},
		"dentist lovelace":  {},
		"nothing like this": {},
	} {
		if got := find(query); !slices.Equal(got, want) {
			t.Errorf("%q finds %q, want %q", query, got, want)
		}
	}
	if got := find(" "); len(got) != 6 || got[0] != "Export at work 0" || got[5] != "Dentist -40" {
		t.Errorf("without a word it has %q", got)
	}

	// Nobody finds what is in a calendar that is hidden.
	c.settings(t, http.MethodPatch, "/accounts/"+account.ID, map[string]any{"hidden": map[string]bool{account.Calendars[0].ID: true}})
	if got := find("review"); len(got) != 0 {
		t.Errorf("in a hidden calendar it finds %q", got)
	}
}

// A server reads what was connected before it started, without being asked.
func TestStart_ReadsTheCalendars(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprint(w, calendarFile)
	}))
	t.Cleanup(service.Close)
	s := newWorkspaceServer(t)
	writeFile(t, filepath.Join(s.configDir, "calendars", "accounts.json"), `[{"id":"1","kind":"address","name":"Mine"}]`)
	if err := (envconfig.Secret{EnvFile: filepath.Join(s.configDir, ".env"), Name: "calendar-1"}).Save(service.URL); err != nil {
		t.Fatal(err)
	}
	s.start()
	waittest.For(t, 10*time.Second, func() bool {
		return strings.Contains(s.ask(http.MethodGet, "/api/calendars").Body.String(), `"name":"Work"`)
	})
}

// slowly is a secret that takes as long to load as something else takes.
type slowly struct {
	calendar.Keeper
	meanwhile func()
}

func (s slowly) Load() (string, error) {
	s.meanwhile()
	return "", nil
}

// The console asks for as long as something is being connected. An account that comes while
// it is answered must not be missing in that answer, or it is never seen.
func TestCalendars_AnAccountThatComesMeanwhile(t *testing.T) {
	t.Parallel()
	c := newCalendarConsole(t, nil)
	c.settings(t, http.MethodPut, "/google/app", c.google.App)
	page := c.settings(t, http.MethodPost, "/google", nil).Connecting.Page
	asked := connectedCalendars{accounts: c.accounts, app: slowly{meanwhile: func() {
		c.google.Browse(t, page)
		waittest.For(t, 10*time.Second, func() bool { return c.accounts.Connecting() == nil })
	}}}
	w := httptest.NewRecorder()
	asked.GetCalendars(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/calendars", nil))
	var s calendarSettings
	if err := json.Unmarshal(w.Body.Bytes(), &s, jsonopt.Read); err != nil {
		t.Fatal(err)
	}
	if s.Connecting == nil && len(s.Accounts) == 0 {
		t.Error("the account is neither asked for nor there")
	}
}
