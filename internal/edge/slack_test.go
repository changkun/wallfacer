// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/device"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/slack"
	"latere.ai/x/wallfacer/internal/slack/slacktest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// slackServer is the server of a computer that shows no messages by itself, and that
// knows no other Slack than there. It returns its address, its crier and its folder.
func slackServer(t *testing.T, there *slacktest.Server) (string, *notice.Crier, string) {
	t.Helper()
	folder := t.TempDir()
	e := edgeOver(t, folder)
	e.agenda.crier = notice.NewCrier(func(context.Context, notice.Notice) error { return errors.New("no desktop") })
	e.devices = deviceRoutes{known: device.Open(filepath.Join(folder, "devices.json"))}
	away := e.tellAway(slack.NewConnection([]string{there.URL}, envconfig.Secret{EnvFile: filepath.Join(folder, ".env"), Name: slackSecret}))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { away.Run(ctx); close(done) }()
	srv := httptest.NewServer(routes(e))
	t.Cleanup(func() { srv.Close(); stop(); <-done })
	return srv.URL + "/api", e.agenda.crier, folder
}

func TestSlack_GetsWhatNobodyHasSeen(t *testing.T) {
	there := slacktest.New(t)
	api, crier, folder := slackServer(t, there)
	got := func() (texts []string) {
		for _, m := range there.Taken() {
			texts = append(texts, m.Text)
		}
		return texts
	}

	var now slack.Status
	if status, code := ask(t, http.MethodGet, api+"/slack", nil, &now); status != http.StatusOK || now != (slack.Status{}) {
		t.Fatalf("before: %d %s %+v", status, code, now)
	}
	if status, code := ask(t, http.MethodPut, api+"/slack", map[string]any{"address": " " + there.Address + "\n"}, &now); status != http.StatusOK || !now.Connected {
		t.Fatalf("connect: %d %s %+v", status, code, now)
	}
	if texts := got(); len(texts) != 1 {
		t.Fatalf("Slack got %q, want the first message", texts)
	}
	if raw, err := os.ReadFile(filepath.Join(folder, "slack.secret")); err != nil || !strings.Contains(string(raw), there.Address) {
		t.Errorf("the address is not where the secrets are: %v", err)
	}
	names, err := SecretNames(filepath.Join(folder, ".env"), folder, folder)
	if err != nil || !slices.Contains(names, slackSecret) {
		t.Errorf("the secrets are %q, %v, without that of Slack", names, err)
	}

	var texts []string
	crier.Say(t.Context(), notice.Notice{Title: "A task waits", Text: "The task waits for you"})
	waittest.For(t, testwait.Limit, func() bool { texts = append(texts, got()...); return len(texts) > 0 })
	if want := []string{"A task waits: The task waits for you"}; !slices.Equal(texts, want) {
		t.Errorf("Slack got %q, want %q", texts, want)
	}

	// Somebody who uses the console sees it there. What comes after they have gone is
	// tested with a clock in the package notice.
	if status, code := ask(t, http.MethodPost, api+"/notices/used", nil, nil); status != http.StatusNoContent {
		t.Fatalf("used: %d %s", status, code)
	}
	crier.Say(t.Context(), notice.Notice{Title: "Another task waits"})

	if status, code := ask(t, http.MethodDelete, api+"/slack", nil, nil); status != http.StatusNoContent {
		t.Fatalf("disconnect: %d %s", status, code)
	}
	if status, _ := ask(t, http.MethodGet, api+"/slack", nil, &now); status != http.StatusOK || now.Connected {
		t.Errorf("after it: %d %+v", status, now)
	}
	if texts := got(); len(texts) > 0 {
		t.Errorf("Slack got %q although somebody was there", texts)
	}
}

// TestSlack_TellsThePersonThatItHasEnded holds that a person learns at the computer why
// nothing comes any more.
func TestSlack_TellsThePersonThatItHasEnded(t *testing.T) {
	there := slacktest.New(t)
	api, crier, _ := slackServer(t, there)
	if status, code := ask(t, http.MethodPut, api+"/slack", map[string]any{"address": there.Address}, nil); status != http.StatusOK {
		t.Fatalf("connect: %d %s", status, code)
	}
	page, stop := crier.Listen(true)
	defer stop()
	there.Refuse(slacktest.Removed)
	crier.Say(t.Context(), notice.Notice{Title: "A task waits"})
	if first, second := <-page, <-page; first.Title != "A task waits" || second.Path != "/settings?tab=notifications" {
		t.Errorf("the page shows %+v and %+v, want that Slack has ended after the first", first, second)
	}
	var now slack.Status
	if ask(t, http.MethodGet, api+"/slack", nil, &now); !now.Ended {
		t.Errorf("status = %+v, want an end", now)
	}
	// It is said once.
	crier.Say(t.Context(), notice.Notice{Title: "Another task waits"})
	if next := <-page; next.Title != "Another task waits" || len(page) > 0 {
		t.Errorf("the page shows %+v and %d more, want what was said", next, len(page))
	}
}

func TestSlack_WhatIsAnswered(t *testing.T) {
	there := slacktest.New(t)
	api, _, folder := slackServer(t, there)
	for _, tt := range []struct {
		address string
		refusal slacktest.Refusal
		status  int
		code    string
	}{
		{"https://example.com/services/a/b/c", slacktest.Refusal{}, http.StatusBadRequest, "slack_address_wrong"},
		{there.Address + "x", slacktest.Refusal{}, http.StatusUnprocessableEntity, "slack_address_refused"},
		{there.Address, slacktest.Prohibited, http.StatusUnprocessableEntity, "slack_address_refused"},
		{there.Address, slacktest.Invalid, http.StatusUnprocessableEntity, "slack_address_refused"},
		{there.Address, slacktest.Unavailable, http.StatusBadGateway, "slack_unavailable"},
	} {
		there.Refuse(tt.refusal)
		if status, code := ask(t, http.MethodPut, api+"/slack", map[string]any{"address": tt.address}, nil); status != tt.status || code != tt.code {
			t.Errorf("%s with %s: %d %s, want %d %s", tt.address, tt.refusal.Word, status, code, tt.status, tt.code)
		}
	}
	there.Refuse(slacktest.Refusal{})

	// A folder in the place of the file cannot be read, written or deleted.
	if err := os.MkdirAll(filepath.Join(folder, "slack.secret", "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		method string
		body   any
		code   string
	}{
		{http.MethodGet, nil, "slack_connection_not_read"},
		{http.MethodPut, map[string]any{"address": there.Address}, "slack_not_saved"},
		{http.MethodDelete, nil, "slack_not_disconnected"},
	} {
		if status, code := ask(t, tt.method, api+"/slack", tt.body, nil); status != http.StatusInternalServerError || code != tt.code {
			t.Errorf("%s: %d %s, want 500 %s", tt.method, status, code, tt.code)
		}
	}
}
