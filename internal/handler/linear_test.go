// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/linear/lineartest"
)

// reachLinear lets a server ask a Linear for tests. Nobody is connected yet.
func (a *api) reachLinear(there *lineartest.Server) {
	a.app.SetLinear(linear.NewConnection(there.URL, envconfig.Secret{EnvFile: a.env, Name: "linear"}))
}

// connectLinear is reachLinear with a connected person.
func (a *api) connectLinear(t *testing.T, there *lineartest.Server) {
	t.Helper()
	a.reachLinear(there)
	wantReply(t, a.do(http.MethodPut, "/api/linear", `{"key":"`+lineartest.Key+`"}`), http.StatusOK, `"connected":true`)
}

func TestLinearConnection(t *testing.T) {
	t.Parallel()
	a, there := newAPI(t), lineartest.New(t, "OPS", "ENG")
	a.reachLinear(there)
	wantReply(t, a.do(http.MethodGet, "/api/linear", ""), http.StatusOK, `{"connected":false,"name":"","ended":false}`)
	wantReply(t, a.do(http.MethodGet, "/api/linear/teams", ""), http.StatusUnauthorized, "linear_not_connected")
	for _, key := range []string{"", "lin_api_wrong"} {
		wantReply(t, a.do(http.MethodPut, "/api/linear", `{"key":"`+key+`"}`), http.StatusBadRequest, "linear_key_refused")
	}
	mara := `{"connected":true,"name":"` + lineartest.Person + `","ended":false}`
	wantReply(t, a.do(http.MethodPut, "/api/linear", `{"key":" `+lineartest.Key+`\n"}`), http.StatusOK, mara)
	wantReply(t, a.do(http.MethodGet, "/api/linear", ""), http.StatusOK, mara)
	wantReply(t, a.do(http.MethodGet, "/api/linear/teams", ""), http.StatusOK, `{"teams":[{"key":"ENG","name":"Team ENG"},{"key":"OPS","name":"Team OPS"}]}`)

	there.Refuse("", lineartest.WrongKey)
	wantReply(t, a.do(http.MethodGet, "/api/linear/teams", ""), http.StatusUnauthorized, "linear_connection_ended")
	wantReply(t, a.do(http.MethodGet, "/api/linear", ""), http.StatusOK, `"ended":true`)

	wantReply(t, a.do(http.MethodDelete, "/api/linear", ""), http.StatusNoContent, "")
	wantReply(t, a.do(http.MethodGet, "/api/linear", ""), http.StatusOK, `"connected":false`)
}

func TestLinearConnection_TheKeyIsInNoAnswer(t *testing.T) {
	t.Parallel()
	a, there := newAPI(t), lineartest.New(t, "ENG")
	a.connectLinear(t, there)
	for _, path := range []string{"/api/linear", "/api/linear/teams", "/api/env", "/api/config", ""} {
		rec := a.do(http.MethodGet, path, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), lineartest.Key) {
			t.Errorf("%s answers %d %s", path, rec.Code, rec.Body)
		}
	}
	for _, how := range []lineartest.Refusal{lineartest.Unavailable, lineartest.WrongKey} {
		there.Refuse("", how)
		if rec := a.do(http.MethodPut, "/api/linear", `{"key":"`+lineartest.Key+`"}`); rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), lineartest.Key) {
			t.Errorf("a key that could not be tried: %d %s", rec.Code, rec.Body)
		}
	}
}

func TestLinearConnection_SaysWhatIsWrong(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	wantReply(t, a.do(http.MethodGet, "/api/linear", ""), http.StatusOK, `"connected":false`)
	for _, ask := range [][3]string{{"PUT", "/api/linear", `{"key":"x"}`}, {"DELETE", "/api/linear"}, {"GET", "/api/linear/teams"}} {
		wantReply(t, a.do(ask[0], ask[1], ask[2]), http.StatusServiceUnavailable, "linear_not_set_up")
	}
	for _, tt := range []struct {
		how    lineartest.Refusal
		status int
		code   string
	}{
		{lineartest.Unavailable, http.StatusBadGateway, "linear_unavailable"},
		{lineartest.Forbidden, http.StatusForbidden, "linear_forbidden"},
		{lineartest.TooMany, http.StatusTooManyRequests, "linear_rate_limit"},
		{lineartest.Refusal{Status: http.StatusOK, Type: "user error"}, http.StatusConflict, "linear_refused"},
	} {
		there := lineartest.New(t)
		a.connectLinear(t, there)
		there.Refuse("", tt.how)
		wantReply(t, a.do(http.MethodGet, "/api/linear/teams", ""), tt.status, tt.code)
	}

	there := lineartest.New(t)
	a.reachLinear(there)
	// A folder in place of the file: it can neither be read nor replaced nor deleted.
	path := filepath.Join(filepath.Dir(a.env), "linear.secret")
	must(t, os.Remove(path))
	must(t, os.MkdirAll(filepath.Join(path, "inside"), 0o700))
	wantReply(t, a.do(http.MethodGet, "/api/linear", ""), http.StatusInternalServerError, "linear_connection_not_read")
	wantReply(t, a.do(http.MethodPut, "/api/linear", `{"key":"`+lineartest.Key+`"}`), http.StatusInternalServerError, "linear_not_saved")
	wantReply(t, a.do(http.MethodDelete, "/api/linear", ""), http.StatusInternalServerError, "linear_not_disconnected")
	wantReply(t, a.do(http.MethodPut, "/api/linear", `[`), http.StatusBadRequest, "invalid_body")
}
