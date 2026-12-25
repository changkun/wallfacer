// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
)

const key = "sk-a-secret"

func byService(t *testing.T, address string) (speech.Listener, speech.Hint) {
	t.Helper()
	c, _ := newChoice(t)
	k := key
	if err := c.SetService(address, "gpt-transcribe", &k); err != nil {
		t.Fatal(err)
	}
	change(t, c, func(s *speech.Settings) { s.By, s.Language = speech.ByService, "de" })
	return listenerOf(t, c)
}

func TestService(t *testing.T) {
	s := speechtest.NewService(t)
	l, hint := byService(t, s.URL)
	hint.Words = []string{"Wallfacer", "Ben Ott"}
	lines, err := l.Listen(t.Context(), speechtest.Join(speechtest.Tone(300, second), speechtest.Quiet(second), speechtest.Tone(500, second)), hint)
	if want := []speech.Line{{Text: " Tone 300. Tone 500."}}; err != nil || !slices.Equal(lines, want) {
		t.Fatalf("got %v, %v, want %v", lines, err, want)
	}
	if l.Timed() {
		t.Error("it says nothing about times")
	}
	req := s.Asked()[0]
	if got, want := fmt.Sprint(req.Fields), "map[language:de model:gpt-transcribe prompt:Wallfacer, Ben Ott response_format:json]"; got != want {
		t.Errorf("it was asked with %s, want %s", got, want)
	}
	if req.Key != "Bearer "+key || req.Sound.Length() != 3*second {
		t.Errorf("it got the key %q and %s of sound", req.Key, req.Sound.Length())
	}
}

// TestService_Problems checks what each status means, and that no error has the key or
// what the service says in it.
func TestService_Problems(t *testing.T) {
	for status, want := range map[int]speech.Problem{
		301: speech.NotThere, 307: speech.NotThere, 400: speech.Unfit, 401: speech.Refused, 402: speech.Limited, 403: speech.Refused,
		404: speech.NotThere, 408: speech.Unreachable, 413: speech.Unfit, 429: speech.Limited, 500: speech.Unreachable, 503: speech.Unreachable,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			l, hint := byService(t, speechtest.NewService(t, status).URL)
			_, err := l.Listen(t.Context(), speechtest.Tone(300, second), hint)
			if got := speech.ProblemOf(err); err == nil || got != want {
				t.Errorf("got %q, %v, want %q", got, err, want)
			}
			if err != nil && (strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "message")) {
				t.Errorf("the error has too much in it: %v", err)
			}
		})
	}
	t.Run("away", func(t *testing.T) {
		s := speechtest.NewService(t)
		l, hint := byService(t, s.URL+"/a-secret-path")
		s.Close()
		if _, err := l.Listen(t.Context(), speechtest.Tone(300, second), hint); speech.ProblemOf(err) != speech.Unreachable || strings.Contains(err.Error(), "a-secret-path") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("another kind of service", func(t *testing.T) {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = fmt.Fprint(w, `<html>what was said`) }))
		defer s.Close()
		l, hint := byService(t, s.URL)
		if _, err := l.Listen(t.Context(), speechtest.Tone(300, second), hint); speech.ProblemOf(err) != speech.NotThere || strings.Contains(err.Error(), "what was said") {
			t.Errorf("got %v", err)
		}
	})
}

// TestService_LeadsElsewhere checks that neither the key nor the sound follow a service to
// another address.
func TestService_LeadsElsewhere(t *testing.T) {
	other := speechtest.NewService(t)
	s := httptest.NewServer(http.RedirectHandler(other.URL+"/v1/audio/transcriptions", http.StatusTemporaryRedirect))
	defer s.Close()
	l, hint := byService(t, s.URL)
	if _, err := l.Listen(t.Context(), speechtest.Tone(300, second), hint); speech.ProblemOf(err) != speech.NotThere {
		t.Errorf("got %v", err)
	}
	if asked := other.Asked(); len(asked) > 0 {
		t.Errorf("the other one was asked: %v", asked)
	}
}
