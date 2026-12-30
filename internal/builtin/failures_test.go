// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/builtin/modeltest"
	"latere.ai/x/wallfacer/internal/harness"
)

// A run that cannot begin says what is in its way, and asks no model.
func TestCannotBegin(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change func(*testing.T, *place)
		says   string
	}{
		"the folder of the work is gone": {func(t *testing.T, a *place) {
			a.request.Cwd = filepath.Join(t.TempDir(), "gone")
		}, "Open the folder of the work"},
		"no place for the conversations": {func(t *testing.T, a *place) {
			a.request.Sessions = filepath.Join(t.TempDir(), "file")
			if err := os.WriteFile(a.request.Sessions, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, "Open the conversations"},
		"a conversation that cannot be named": {func(_ *testing.T, a *place) {
			a.request.SessionID = "../other"
		}, "conversation"},
		"an address that nobody answers": {func(_ *testing.T, a *place) {
			nobody := httptest.NewServer(http.NotFoundHandler())
			nobody.Close()
			a.request.Model = "latere/anthropic/claude-opus-5.6"
			a.environ = append(a.environ, "LATERE_API_KEY=k", "LATERE_BASE_URL="+nobody.URL)
		}, "does not answer"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := modeltest.Serve(t)
			a := at(t, p)
			tc.change(t, a)
			out, _, code := a.run()
			if code == 0 || !out.Failed || !strings.Contains(out.Answer, tc.says) {
				t.Errorf("ended with %d: %+v", code, out)
			}
			if asked := p.Asked(); len(asked) > 0 {
				t.Errorf("a model was asked %d times", len(asked))
			}
		})
	}
}

// Once the library works on Windows, this test fails there, and errNotOnWindows can go.
func TestNotOnWindowsYet(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "windows" {
		t.Skip("only Windows cannot keep a conversation")
	}
	out, _, code := at(t, modeltest.Serve(t)).start()
	if want := "The built-in agent does not work on Windows yet. Choose a model of another account."; code == 0 || out.Answer != want {
		t.Errorf("ended with %d and %q, want %q", code, out.Answer, want)
	}
}

// Without a folder in the request, the agent works where it was started.
func TestWorksWhereItIs(t *testing.T) {
	a := at(t, modeltest.Serve(t, modeltest.Runs+"echo here > here.txt"))
	t.Chdir(a.request.Cwd)
	folder := a.request.Cwd
	a.request.Cwd = ""
	if out, _, _ := a.run(); out.Failed {
		t.Fatalf("%+v", out)
	}
	a.request.Cwd = folder
	if got := a.file("here.txt"); got != "here\n" {
		t.Errorf("the file has %q", got)
	}
}

// What the address with the models of several makers says about a key.
func TestOffered(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		status int
		list   string
		want   []string
		says   string // of the list, and of a run that needs it
	}{
		"some":                            {status: http.StatusOK, list: modeltest.Offers, want: []string{"openai/gpt-6-sol", "anthropic/claude-opus-5", "anthropic/claude-haiku-5.5", "anthropic/claude-opus-5.6"}},
		"none":                            {status: http.StatusOK, list: `{"data":[]}`, want: []string{}},
		"a key that is refused":           {status: http.StatusForbidden, says: "the key was refused (403 Forbidden)"},
		"an address that is down for now": {status: http.StatusBadGateway, says: "ask for the models: 502 Bad Gateway"},
		"something else than a list":      {status: http.StatusOK, list: `<html>`, says: "read the models"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasSuffix(r.URL.Path, "/v1/models") {
					http.NotFound(w, r)
					return
				}
				if got := r.Header.Get("Authorization"); got != "Bearer key" {
					t.Errorf("asked with %q", got)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.list))
			}))
			defer server.Close()
			got, err := Offered(t.Context(), server.URL+"/v1", "key")
			if tc.says == "" && (err != nil || !slices.Equal(got, tc.want)) {
				t.Errorf("got %q, %v, want %q", got, err, tc.want)
			}
			if tc.says != "" && (err == nil || !strings.Contains(err.Error(), tc.says)) {
				t.Errorf("got %q, %v, want an error that has %q", got, err, tc.says)
			}
			if len(tc.want) > 0 {
				return
			}
			_, err = connect(t.Context(), "latere/", []string{"LATERE_API_KEY=key", "LATERE_BASE_URL=" + server.URL})
			if err == nil {
				t.Error("a model was chosen")
			} else if tc.says == "" && !strings.Contains(err.Error(), "this key may use no model") {
				t.Errorf("a key without a model gives %v", err)
			}
		})
	}
	nobody := httptest.NewServer(http.NotFoundHandler())
	nobody.Close()
	if got, err := Offered(t.Context(), nobody.URL, "key"); err == nil {
		t.Errorf("an address that nobody answers has %q", got)
	}
}

// brokenPipe is an output that nobody reads any more.
type brokenPipe struct{ lines int }

func (b *brokenPipe) Write([]byte) (int, error) { b.lines++; return 0, errors.New("nobody reads this") }

// Only Wallfacer starts the agent, and a run whose events are lost has failed.
func TestInputAndOutput(t *testing.T) {
	t.Parallel()
	var out, errs bytes.Buffer
	if code := Main(t.Context(), strings.NewReader("do the work"), &out, &errs, nil); code != 2 || out.Len() > 0 || !strings.Contains(errs.String(), "is started by Wallfacer itself") {
		t.Errorf("a request that is none ends with %d, %q, %q", code, out.String(), errs.String())
	}
	h, _ := harness.Lookup(harness.BuiltIn())
	a := at(t, modeltest.Serve(t))
	command, err := h.Launch(a.request)
	if err != nil {
		t.Fatal(err)
	}
	errs.Reset()
	pipe := &brokenPipe{}
	if code := Main(t.Context(), command.Input, pipe, &errs, a.environ); code != 1 || pipe.lines != 1 || !strings.Contains(errs.String(), "nobody reads this") {
		t.Errorf("without a reader it ends with %d after %d lines: %s", code, pipe.lines, errs.String())
	}
}
