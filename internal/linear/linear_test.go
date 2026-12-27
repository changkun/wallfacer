// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package linear_test

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/issues"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/linear/lineartest"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/oteltest"
)

func secret(t *testing.T) envconfig.Secret {
	return envconfig.Secret{EnvFile: filepath.Join(t.TempDir(), ".env"), Name: "linear"}
}

// connected returns the connection of the person of server, and where it is kept.
func connected(t *testing.T, server *lineartest.Server) (*linear.Connection, envconfig.Secret) {
	t.Helper()
	kept := secret(t)
	c := linear.NewConnection(server.URL, kept)
	if _, err := c.Connect(t.Context(), lineartest.Key); err != nil {
		t.Fatal(err)
	}
	server.Asked()
	return c, kept
}

func wantStatus(t *testing.T, c *linear.Connection, want linear.Status) {
	t.Helper()
	if got, err := c.Status(); err != nil || got != want {
		t.Errorf("the connection is %+v, %v; want %+v", got, err, want)
	}
}

var mara = linear.Status{Connected: true, Name: lineartest.Person}

func TestAKeyIsTriedBeforeItIsKept(t *testing.T) {
	server := lineartest.New(t, "ENG")
	kept := secret(t)
	c := linear.NewConnection(server.URL, kept)
	wantStatus(t, c, linear.Status{})
	for _, wrong := range []string{"lin_api_another", "two\nlines", "ключ", "a b"} {
		if _, err := c.Connect(t.Context(), wrong); !errors.Is(err, issues.ErrEnded) || strings.Contains(err.Error(), wrong) {
			t.Errorf("the key %q: %v", wrong, err)
		}
	}
	wantStatus(t, c, linear.Status{})
	if got, err := c.Connect(t.Context(), lineartest.Key); err != nil || got != mara {
		t.Fatalf("%+v, %v", got, err)
	}
	if _, err := c.Connect(t.Context(), "lin_api_another"); err == nil {
		t.Error("another key was accepted")
	}
	wantStatus(t, c, mara)

	after := linear.NewConnection(server.URL, kept)
	wantStatus(t, after, mara)
	if err := after.Disconnect(); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, after, linear.Status{})
	wantStatus(t, linear.NewConnection(server.URL, kept), linear.Status{})
}

func TestAKeyThatEnds(t *testing.T) {
	server := lineartest.New(t, "ENG")
	c, kept := connected(t, server)
	server.Refuse("", lineartest.WrongKey)
	if _, err := c.Teams(t.Context()); !errors.Is(err, issues.ErrEnded) {
		t.Errorf("a key that has ended: %v", err)
	}
	ended := linear.Status{Connected: true, Name: lineartest.Person, Ended: true}
	wantStatus(t, c, ended)
	wantStatus(t, linear.NewConnection(server.URL, kept), ended)
	server.Asked()
	if _, err := c.Teams(t.Context()); !errors.Is(err, issues.ErrEnded) || len(server.Asked()) != 0 {
		t.Errorf("it was asked again with a key that has ended: %v", err)
	}
	server.Refuse("", lineartest.Refusal{})
	if got, err := c.Connect(t.Context(), lineartest.Key); err != nil || got != mara {
		t.Errorf("a key in its place: %+v, %v", got, err)
	}
}

func TestLinearIsLeftAloneAfterTooManyRequests(t *testing.T) {
	server := lineartest.New(t, "ENG")
	for _, limit := range []lineartest.Refusal{lineartest.TooMany, {Status: http.StatusBadRequest, Type: "ratelimited"}} {
		c, _ := connected(t, server)
		server.Refuse("", limit)
		_, first := c.Teams(t.Context())
		server.Refuse("", lineartest.Refusal{})
		_, second := c.Teams(t.Context())
		if !errors.Is(first, issues.ErrLimited) || !errors.Is(second, issues.ErrLimited) {
			t.Errorf("%v, then %v", first, second)
		}
		if asked := server.Asked(); len(asked) != 1 {
			t.Errorf("it was asked %v", asked)
		}
	}
}

func TestTheTeamsOfAPerson(t *testing.T) {
	server := lineartest.New(t, "OPS", "ENG")
	c, _ := connected(t, server)
	teams, err := c.Teams(t.Context())
	if want := []linear.Team{{Key: "ENG", Name: "Team ENG"}, {Key: "OPS", Name: "Team OPS"}}; err != nil || !slices.Equal(teams, want) {
		t.Errorf("%v, %v", teams, err)
	}
}

func TestOnlyTheNewestCommentsAreRead(t *testing.T) {
	server := lineartest.New(t, "ENG")
	c, _ := connected(t, server)
	issue := lineartest.Issue{Name: "ENG-1", Text: "It is slow."}
	for n := range 23 {
		issue.Comments = append(issue.Comments, lineartest.Comment{Author: "anna", Text: fmt.Sprint("comment ", n+1)})
	}
	server.Set(issue)
	text, err := c.Read(t.Context(), issues.Ref{Source: "ENG", ID: "ENG-1"})
	if err != nil || text.Earlier != 3 || len(text.Posts) != 21 {
		t.Fatalf("%+v, %v", text, err)
	}
	if first, last := text.Posts[1].Text, text.Posts[20].Text; first != "comment 4" || last != "comment 23" {
		t.Errorf("the comments are from %q to %q", first, last)
	}
	if author := text.Posts[0].Author; author != "Sentry" {
		t.Errorf("an issue that a program made is by %q", author)
	}
}

func TestTheNameOfAnIssue(t *testing.T) {
	for name, want := range map[string]issues.Ref{
		"ENG-12": {Source: "ENG", ID: "ENG-12"}, "eng-12": {Source: "ENG", ID: "ENG-12"}, "Q4_2-7": {Source: "Q4_2", ID: "Q4_2-7"},
		"12": {}, "#12": {}, "2026-12": {}, "ENG-0": {}, "ENG-": {}, "ENG-1x": {}, "week-one": {}, "ENG-12\n": {}, "": {},
	} {
		if got, ok := linear.Named(name); got != want || ok != (want != issues.Ref{}) {
			t.Errorf("%q is %v, %v; want %v", name, got, ok, want)
		}
	}
}

func TestAnAddressOfAnotherWorkspaceIsNoneOfTheKey(t *testing.T) {
	c, _ := connected(t, lineartest.New(t, "ENG"))
	for address, want := range map[string]bool{
		"https://linear.app/acme/issue/ENG-12": true, "https://linear.app/Acme/issue/eng-12/words/": true,
		"https://linear.app/other/issue/ENG-12": false, "https://linear.app/acme/project/ENG-12": false, "https://linear.app/acme": false,
		"http://linear.app/acme/issue/ENG-12": false, "https://linear.app.evil.example/acme/issue/ENG-12": false,
	} {
		if _, ok := c.At(address); ok != want {
			t.Errorf("%s: %v, want %v", address, ok, want)
		}
	}
}

func TestAnIssueIsClosed(t *testing.T) {
	server := lineartest.New(t, "ENG")
	c, _ := connected(t, server)
	server.Set(lineartest.Issue{Name: "ENG-1"}, lineartest.Issue{Name: "ENG-2", State: "canceled"})
	for name, want := range map[string]string{"ENG-1": "completed", "ENG-2": "canceled"} {
		for range 2 {
			if err := c.Close(t.Context(), issues.Ref{Source: "ENG", ID: name}); err != nil {
				t.Errorf("close %s: %v", name, err)
			}
			if got := server.State(name); got != want {
				t.Errorf("%s is %s, want %s", name, got, want)
			}
		}
	}
	changes := slices.DeleteFunc(server.Asked(), func(field string) bool { return field != "issueUpdate" })
	if len(changes) != 1 {
		t.Errorf("it was changed %d times", len(changes))
	}
}

func TestAnIssueThatCannotBeClosed(t *testing.T) {
	for _, c := range []struct {
		name, field string
		how         lineartest.Refusal
		want        error
	}{
		{"ENG-9", "", lineartest.Refusal{}, issues.ErrNotFound},
		{"ENG-1", "issueUpdate", lineartest.Forbidden, issues.ErrForbidden},
		{"ENG-1", "issueUpdate", lineartest.Refusal{Status: http.StatusOK, Type: "usage limit exceeded"}, issues.ErrRefused},
		{"ENG-1", "issue", lineartest.Refusal{Status: http.StatusOK, Type: "feature not accessible"}, issues.ErrForbidden},
	} {
		server := lineartest.New(t, "ENG")
		on, _ := connected(t, server)
		server.Set(lineartest.Issue{Name: "ENG-1"})
		server.Refuse(c.field, c.how)
		if err := on.Close(t.Context(), issues.Ref{Source: "ENG", ID: c.name}); !errors.Is(err, c.want) {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

// answers returns a connection to a server that says the same to every question.
func answers(t *testing.T, data ...string) *linear.Connection {
	kept := secret(t)
	if err := kept.Save(`{"key":"` + lineartest.Key + `","name":"Mara","workspace":"acme"}`); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(data[0]))
		data = append(data[1:], data[0])
	}))
	t.Cleanup(server.Close)
	return linear.NewConnection(server.URL, kept)
}

func TestAnswersThatLinearCouldGive(t *testing.T) {
	ref := issues.Ref{Source: "ENG", ID: "ENG-1"}
	open := `{"data":{"issue":{"id":"1","state":{"type":"started"},"team":{"states":{"nodes":[%s]}}}}}`
	for name, c := range map[string]struct {
		answers []string
		want    error
	}{
		"no issue":                    {[]string{`{"data":{"issue":null}}`}, issues.ErrNotFound},
		"a team without a last state": {[]string{fmt.Sprintf(open, "")}, issues.ErrRefused},
		"no success":                  {[]string{fmt.Sprintf(open, `{"id":"2","position":1}`), `{"data":{"issueUpdate":{"success":false}}}`}, issues.ErrRefused},
	} {
		if err := answers(t, c.answers...).Close(t.Context(), ref); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	if _, err := answers(t, `{"data":{"issue":null}}`).Read(t.Context(), ref); !errors.Is(err, issues.ErrNotFound) {
		t.Errorf("no issue: %v", err)
	}
	if _, err := answers(t, `<html>secret text`).Read(t.Context(), ref); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("an answer in another form: %v", err)
	}
	nobody := `{"data":{"teams":{"nodes":[{"key":"ENG"}]},"issues":{"nodes":[{"identifier":"ENG-1","creator":null}]}}}`
	if found, err := answers(t, nobody).Open(t.Context(), "ENG"); err != nil || len(found) != 1 || found[0].Author != "somebody" {
		t.Errorf("an issue of nobody: %+v, %v", found, err)
	}
}

func TestTheKeyIsInNoErrorAndNoAnswer(t *testing.T) {
	server := lineartest.New(t, "ENG")
	c, kept := connected(t, server)
	var said []string
	for _, how := range []lineartest.Refusal{lineartest.Unavailable, lineartest.Forbidden, lineartest.TooMany, lineartest.WrongKey} {
		server.Refuse("", how)
		c := linear.NewConnection(server.URL, kept)
		if _, err := c.Teams(t.Context()); err != nil {
			said = append(said, err.Error())
		}
	}
	if err := kept.Save("{" + lineartest.Key); err != nil {
		t.Fatal(err)
	}
	if _, err := linear.NewConnection(server.URL, kept).Status(); !errors.Is(err, linear.ErrNotRead) {
		t.Errorf("what is kept in another form: %v", err)
	} else {
		said = append(said, err.Error())
	}
	status, err := c.Status()
	if err != nil || len(said) != 5 {
		t.Fatalf("%v, %v", said, err)
	}
	if all := fmt.Sprintf("%v %+v", said, status); strings.Contains(all, lineartest.Key) {
		t.Errorf("the key is in %s", all)
	}
}

func TestWhatCannotBeKept(t *testing.T) {
	var log bytes.Buffer
	logger.Adopt(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { logger.Init("text") })
	server := lineartest.New(t, "ENG")
	c, kept := connected(t, server)
	folder := filepath.Dir(kept.EnvFile)
	// A folder in place of the file: it can neither be read nor replaced nor deleted.
	path := filepath.Join(folder, "linear.secret")
	if err := errors.Join(os.Remove(path), os.MkdirAll(filepath.Join(path, "inside"), 0o700)); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Connect(t.Context(), lineartest.Key); !errors.Is(err, linear.ErrNotKept) {
		t.Errorf("a key that could not be kept: %v", err)
	}
	if err := c.Disconnect(); err == nil {
		t.Error("a key that could not be deleted is said to be gone")
	}
	server.Refuse("", lineartest.WrongKey)
	if _, err := c.Teams(t.Context()); !errors.Is(err, issues.ErrEnded) {
		t.Errorf("a key that has ended: %v", err)
	}
	wantStatus(t, c, linear.Status{Connected: true, Name: lineartest.Person, Ended: true})
	if said := log.String(); said == "" || strings.Contains(said, lineartest.Key) {
		t.Errorf("the log says %q", said)
	}
	after := linear.NewConnection(server.URL, kept)
	if _, err := after.Status(); !errors.Is(err, linear.ErrNotRead) {
		t.Errorf("what cannot be read: %v", err)
	}
	if _, err := after.Teams(t.Context()); !errors.Is(err, linear.ErrNotRead) {
		t.Errorf("a question without a key: %v", err)
	}
}

func TestRequestsCarryTheTrace(t *testing.T) {
	rec := oteltest.Install(t)
	server := oteltest.NewServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"viewer":{"name":"Mara"}}}`))
	}))
	if _, err := linear.NewConnection(server.URL, secret(t)).Connect(t.Context(), lineartest.Key); err != nil {
		t.Fatal(err)
	}
	server.RequireTraceparent(t)
	if names := oteltest.SpanNames(rec, trace.SpanKindClient); len(names) == 0 {
		t.Error("no span of a request was recorded")
	}
}
