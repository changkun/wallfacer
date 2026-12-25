// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package calendar_test

import (
	"context"
	"testing"
	"testing/synctest"

	"latere.ai/x/wallfacer/internal/calendar"
)

// google has a service of a Google account for each secret.
func (w *world) google(secret, person string, events ...calendar.Event) {
	w.serve(secret, events...).calendars[0].Account = person
}

// allows is a person who allows it once answer is closed.
func allows(secret string, answer <-chan struct{}) func(context.Context, func(string)) (string, error) {
	return func(ctx context.Context, show func(string)) (string, error) {
		show("https://accounts.example.com/?state=x")
		select {
		case <-answer:
			return secret, nil
		case <-ctx.Done():
			return "", problem(calendar.NoAnswer)
		}
	}
}

func TestConnect(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		w.google("grant-1", "ana@example.com", eventAt("Standup", 9))
		answer := make(chan struct{})
		w.ask = allows("grant-1", answer)
		a := w.open()
		if err := a.Connect(t.Context(), calendar.KindGoogle); err != nil {
			t.Fatal(err)
		}
		if c := a.Connecting(); c == nil || c.Kind != calendar.KindGoogle || c.Page != "https://accounts.example.com/?state=x" || c.Problem != "" {
			t.Errorf("got %+v", c)
		}
		if got := accounts(t, a); len(got) != 0 {
			t.Errorf("got %+v before the person has allowed it", got)
		}
		close(answer)
		synctest.Wait()
		if c := a.Connecting(); c != nil {
			t.Errorf("got %+v", c)
		}
		got := accounts(t, a)
		if len(got) != 1 || got[0].Name != "ana@example.com" || got[0].Of != "ana@example.com" || got[0].Kind != calendar.KindGoogle {
			t.Fatalf("got %+v", got)
		}
		wantTitles(t, a, "Standup")

		// Google has ended the connection, and the person allows it again.
		if err := a.Change(got[0].ID, "Work", map[string]bool{got[0].Calendars[0].ID: false}); err != nil {
			t.Fatal(err)
		}
		w.google("grant-2", "ana@example.com", eventAt("Retro", 9))
		w.ask = allows("grant-2", answer)
		if err := a.Connect(t.Context(), calendar.KindGoogle); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		wantTitles(t, a, "Retro")
		if again := accounts(t, a); len(again) != 1 || again[0].ID != got[0].ID || again[0].Name != "Work" {
			t.Errorf("got %+v, want the same account", again)
		}
		if len(w.secrets) != 1 || w.secrets["calendar-"+got[0].ID] != "grant-2" {
			t.Errorf("the secrets are %v", w.secrets)
		}

		w.google("grant-3", "ana@example.org")
		w.ask = allows("grant-3", answer)
		if err := a.Connect(t.Context(), calendar.KindGoogle); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if both := accounts(t, a); len(both) != 2 {
			t.Errorf("got %+v, want the account of the other person too", both)
		}
	})
}

// A Mac has the calendars of many accounts, and is one of wallfacer.
func TestConnect_TheMac(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		w.google("", "iCloud", eventAt("Standup", 9))
		answer := make(chan struct{})
		close(answer)
		w.ask = allows("", answer)
		a := w.open()
		for range 2 {
			if err := a.Connect(t.Context(), calendar.KindMac); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
		}
		if got := accounts(t, a); len(got) != 1 || got[0].Name != "Calendar of this Mac" || got[0].Of != "" || got[0].Calendars[0].Account != "iCloud" {
			t.Errorf("got %+v", got)
		}
	})
}

func TestConnect_ThatDoesNotWork(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		a := w.open()
		w.ask = func(context.Context, func(string)) (string, error) { return "", problem(calendar.Denied) }
		if err := a.Connect(t.Context(), calendar.KindGoogle); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if c := a.Connecting(); c == nil || c.Problem != calendar.Denied || c.Page != "" {
			t.Errorf("got %+v", c)
		}
		// It is allowed, but nothing can be read.
		w.google("grant-1", "ana@example.com")
		w.services["grant-1"].err = problem(calendar.APIOff)
		answer := make(chan struct{})
		close(answer)
		w.ask = allows("grant-1", answer)
		if err := a.Connect(t.Context(), calendar.KindGoogle); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		if c := a.Connecting(); c == nil || c.Problem != calendar.APIOff {
			t.Errorf("got %+v", c)
		}
		if got := accounts(t, a); len(got) != 0 || len(w.secrets) != 0 {
			t.Errorf("accounts %+v and secrets %v are left", got, w.secrets)
		}
		a.Cancel()
		if c := a.Connecting(); c != nil {
			t.Errorf("got %+v", c)
		}
		if err := a.Connect(t.Context(), calendar.KindAddress); err == nil {
			t.Error("a person was asked for an address")
		}
	})
}

func TestConnect_GivenUp(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newWorld(t)
		w.ask = allows("grant-1", nil)
		a := w.open()
		connect := func() {
			t.Helper()
			if err := a.Connect(t.Context(), calendar.KindGoogle); err != nil {
				t.Fatal(err)
			}
		}
		connect()
		connect() // a second press takes the place of the first
		a.Cancel()
		if c := a.Connecting(); c != nil {
			t.Errorf("got %+v", c)
		}
		connect()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		a.Run(ctx) // The end of the server is one of what it waits for.
		if c := a.Connecting(); c != nil {
			t.Errorf("got %+v after the end", c)
		}
		if err := a.Connect(t.Context(), calendar.KindGoogle); err == nil {
			t.Error("a person was asked after the end")
		}
	})
}
