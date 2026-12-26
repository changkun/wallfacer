// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/calendar"
	"latere.ai/x/wallfacer/internal/calendar/google/googletest"
	"latere.ai/x/wallfacer/internal/calendar/mac"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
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
