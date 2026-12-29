// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package client

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/joining"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
)

// answering returns a server that gives the answers in turn, the last one again
// and again.
func answering(t *testing.T, answers ...http.HandlerFunc) Server {
	t.Helper()
	next := make(chan http.HandlerFunc, len(answers))
	for _, a := range answers {
		next <- a
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := <-next
		if len(next) == 0 {
			next <- answer
		}
		answer(w, r)
	}))
	t.Cleanup(srv.Close)
	return Server(srv.URL)
}

func says(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

// The address of the page is given to a browser, on Windows through a shell.
func TestAsk_OpensNoPageThatIsNone(t *testing.T) {
	for address, good := range map[string]bool{
		"https://wallfacer.example.com/connect?code=ABCD-EFGH":      true,
		"http://[::1]:8080/connect?code=ABCD-EFGH":                  true,
		"https://wallfacer.example.com/connect?code=ABCD-EFGH&calc": false,
		"https://wallfacer.example.com&calc/connect?code=ABCD-EFGH": false,
		"file:///etc/passwd":                                          false,
		"javascript:alert(1)//connect?code=ABCD-EFGH":                 false,
		"https://wallfacer.example.com/signin?code=ABCD-EFGH":         false,
		"https://wallfacer.example.com/connect?code=ABCD-EFGH\\ncalc": false,
		"": false,
	} {
		_, err := answering(t, says(http.StatusCreated, `{"code":"ABCD-EFGH","secret":"s","seconds":600,"address":"`+address+`"}`)).Ask(t.Context(), "laptop")
		if (err == nil) != good {
			t.Errorf("%q: %v", address, err)
		}
	}
}

func TestAsk_SaysWhatIsWrong(t *testing.T) {
	for name, tt := range map[string]struct {
		answer http.HandlerFunc
		want   string
	}{
		"no sign-in":     {says(http.StatusNotFound, `{"error":{"code":"unknown_endpoint","message":"This server has no such endpoint."}}`), "no sign-in service"},
		"its own words":  {says(http.StatusServiceUnavailable, `{"error":{"code":"too_many_joins","message":"Too many computers wait."}}`), "Too many computers wait."},
		"another server": {says(http.StatusNotFound, "<html>404"), "does not answer as a server of Wallfacer does (404 Not Found)"},
		"a page":         {says(http.StatusOK, "<html>"), "does not answer as a server of Wallfacer does"},
		"a redirect":     {http.RedirectHandler("https://wallfacer.example.com/", http.StatusMovedPermanently).ServeHTTP, "leads to https://wallfacer.example.com/"},
	} {
		if _, err := answering(t, tt.answer).Ask(t.Context(), "laptop"); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: %v, want %q", name, err, tt.want)
		}
	}
	if _, err := Server("http://127.0.0.1:1").Ask(t.Context(), "laptop"); err == nil || !strings.Contains(err.Error(), "http://127.0.0.1:1 does not answer") {
		t.Errorf("a server that is away: %v", err)
	}
}

// While a person looks for the page, the server can be started again. The
// computer waits on.
func TestAwait_GetsOverAFault(t *testing.T) {
	s := answering(t,
		says(http.StatusBadGateway, "<html>"),
		says(http.StatusInternalServerError, `{"error":{"code":"internal","message":"The request could not be completed."}}`),
		says(http.StatusOK, `{"token":""}`),
		says(http.StatusOK, `{"token":"t-1","id":"e-1","person":"Ada"}`))
	grant, err := s.Await(t.Context(), joining.Offer{Secret: "s", Seconds: 60})
	if err != nil || grant.Token != "t-1" || grant.ID != "e-1" || grant.Person != "Ada" {
		t.Errorf("got %+v, %v", grant, err)
	}
}

func TestAwait_EndsWithTheCode(t *testing.T) {
	over := answering(t, says(http.StatusGone, `{"error":{"code":"join_over","message":"The code has expired."}}`))
	if _, err := over.Await(t.Context(), joining.Offer{Seconds: 60}); !errors.Is(err, ErrLate) {
		t.Errorf("the server says that it is over: %v", err)
	}
	waiting := answering(t, says(http.StatusOK, `{"token":""}`))
	if _, err := waiting.Await(t.Context(), joining.Offer{Seconds: 1}); !errors.Is(err, ErrLate) {
		t.Errorf("the time is over: %v", err)
	}
	refused := answering(t, says(http.StatusBadRequest, `{"error":{"code":"invalid_body","message":"The request is not valid."}}`))
	if _, err := refused.Await(t.Context(), joining.Offer{Seconds: 60}); err == nil || errors.Is(err, ErrLate) {
		t.Errorf("the server refuses it: %v", err)
	}
}

func TestLeave_WhenItIsGoneAlready(t *testing.T) {
	gone := answering(t, says(http.StatusUnauthorized, `{"error":{"code":"edge_token_invalid","message":"This computer is no longer connected."}}`))
	if err := gone.Leave(t.Context(), "t-1"); err != nil {
		t.Error(err)
	}
	if _, err := gone.Account(t.Context(), "t-1"); !errors.Is(err, ErrGone) {
		t.Errorf("got %v", err)
	}
}

// Whoever takes a computer away has to learn that the server still counts it.
func TestLeave_WhenTheServerDidNotTakeItAway(t *testing.T) {
	faulty := answering(t, says(http.StatusInternalServerError, `{"error":{"code":"internal","message":"The request could not be completed."}}`))
	if err := faulty.Leave(t.Context(), "t-1"); err == nil {
		t.Error("a fault of the server counts as left")
	}
	if err := Server("http://127.0.0.1:1").Leave(t.Context(), "t-1"); err == nil {
		t.Error("a server that is away counts as left")
	}
}

// What stands in front of a server can cut an answer short. What came until
// then is not believed, even if it can be read.
func TestAccount_WhenTheAnswerBreaksOff(t *testing.T) {
	cut := answering(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = io.WriteString(w, `{"id":"e-1"}`)
	})
	if account, err := cut.Account(t.Context(), "t-1"); err == nil {
		t.Errorf("got %+v, %v", account, err)
	}
}

func TestRules_OfTheOrganization(t *testing.T) {
	for name, tt := range map[string]struct {
		answer http.HandlerFunc
		number int64
		err    error
	}{
		"some":                      {says(http.StatusOK, `{"number":3,"organization":"Acme","owner":true,"rules":{"land":"pull"}}`), 3, nil},
		"a server before there was": {says(http.StatusNotFound, `{"error":{"code":"unknown_endpoint","message":"This server has no such endpoint."}}`), 0, nil},
		"a computer that is gone":   {says(http.StatusUnauthorized, `{"error":{"code":"edge_token_invalid","message":"This computer is no longer connected."}}`), 0, ErrGone},
	} {
		got, ok, err := answering(t, tt.answer).Rules(t.Context(), "t-1", rules.Report{Number: 2, Version: "v1"})
		if !errors.Is(err, tt.err) || got.Number != tt.number || ok != (tt.number > 0) {
			t.Errorf("%s: %+v, %v, %v", name, got, ok, err)
		}
	}
}

// A server is not believed: what it proposes is what a person reads before they take it.
func TestShipping_IsLookedAt(t *testing.T) {
	good := shipchoice.Suggested{Shipping: shipchoice.Shipping{Land: shipchoice.LandPull, Release: shipchoice.ReleaseNone}, Check: "make check"}
	for name, tt := range map[string]struct {
		answer http.HandlerFunc
		want   shipchoice.Suggested
		err    error
	}{
		"a proposal":                {says(http.StatusOK, `{"shipping":{"land":"pull","check":"make check","release":"none","command":""}}`), good, nil},
		"none":                      {says(http.StatusOK, `{"shipping":null}`), shipchoice.Suggested{}, nil},
		"a server before there was": {says(http.StatusNotFound, `{"error":{"code":"unknown_endpoint","message":"This server has no such endpoint."}}`), shipchoice.Suggested{}, nil},
		"no way to land":            {says(http.StatusOK, `{"shipping":{"land":"ftp","check":"","release":"none","command":""}}`), shipchoice.Suggested{}, shipchoice.ErrLand},
		"a hidden character":        {says(http.StatusOK, `{"shipping":{"land":"push","check":"make\u200b check","release":"none","command":""}}`), shipchoice.Suggested{}, shipchoice.ErrHidden},
		"a computer that is gone":   {says(http.StatusUnauthorized, `{"error":{"code":"edge_token_invalid","message":"This computer is no longer connected."}}`), shipchoice.Suggested{}, ErrGone},
	} {
		got, said, err := answering(t, tt.answer).Shipping(t.Context(), "t-1")
		if !errors.Is(err, tt.err) || said != (tt.want != shipchoice.Suggested{}) || said && got != tt.want {
			t.Errorf("%s: %+v, %v, %v", name, got, said, err)
		}
	}
}
