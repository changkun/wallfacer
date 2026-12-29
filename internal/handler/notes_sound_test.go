// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/pkg/wait/waittest"

	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
)

// listenBy has a service write down what is said, and keeps the sound as long as keep
// says.
func (a *api) listenBy(t *testing.T, service *speechtest.Service, keep speech.Keep) *speech.Choice {
	t.Helper()
	dir := t.TempDir()
	c := speech.New(filepath.Join(dir, "recording.json"), &speechtest.Keeper{}, filepath.Join(dir, "sound"))
	a.h.SetSpeech(c)
	must(t, c.SetService(service.URL, "m", nil))
	must(t, c.Change(func(s *speech.Settings) { s.By, s.Keep = speech.ByService, keep }))
	return c
}

// startRecording begins to record a note and returns the ID of the recording.
func (a *api) startRecording(t *testing.T, note string, call bool) string {
	t.Helper()
	rec := a.do(http.MethodPost, "/notes/"+note+"/sound", body(t, map[string]any{"call": call}))
	wantReply(t, rec, http.StatusCreated, `"state":"recording"`)
	return decode[struct{ Recording string }](t, rec).Recording
}

func (a *api) sendSound(t *testing.T, note, recording, side string, at int, w speech.Wave) {
	t.Helper()
	wantReply(t, a.do(http.MethodPut, fmt.Sprintf("/notes/%s/sound/%s?recording=%s&at=%d", note, side, recording, at), string(w.Bytes())), http.StatusNoContent, "")
}

// record records a note from its beginning to its end.
func (a *api) record(t *testing.T, note string, w speech.Wave) {
	t.Helper()
	recording := a.startRecording(t, note, false)
	a.sendSound(t, note, recording, "me", 0, w)
	wantReply(t, a.do(http.MethodPost, "/notes/"+note+"/sound/stop", body(t, map[string]any{"recording": recording})), http.StatusOK, `"state":"waiting"`)
}

// TestNotes_Recorded records both sides of a call, and reads what was said.
func TestNotes_Recorded(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.listenBy(t, speechtest.NewService(t), speech.KeepNot)
	wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"speech":true`)
	n := a.note(t, map[string]any{"title": "Call"})
	recording := a.startRecording(t, n.ID, true)
	a.sendSound(t, n.ID, recording, "others", speech.Rate*3, speechtest.Tone(500, time.Second))
	a.sendSound(t, n.ID, recording, "me", 0, speechtest.Tone(300, 2*time.Second))
	a.sendSound(t, n.ID, recording, "me", 0, speechtest.Tone(300, 2*time.Second))
	wantReply(t, a.do(http.MethodPost, "/notes/"+n.ID+"/sound/stop", `{}`), http.StatusOK, `"state":"waiting"`)
	a.settle(t)
	n = a.readNote(t, n.ID)
	if s := n.Sound; s.Busy() || s.State != notes.NoSound || s.Seconds != 4 || s.Heard != 4 {
		t.Errorf("the sound is %+v", s)
	}
	wantReply(t, a.do(http.MethodGet, "/notes/"+n.ID+"/transcript", ""), http.StatusOK,
		`{"lines":[{"at":0,"speaker":"Me","text":"Tone 300."},{"at":2,"speaker":"Others","text":"Tone 500."}]}`)
	wantReply(t, a.do(http.MethodGet, "/notes/"+n.ID+"/sound", ""), http.StatusNotFound, `"code":"note_no_sound"`)
}

// TestNotes_RecordedIsWrittenUp checks that a note without an event is written up when its
// recording has ended, and again after a further one, and that nobody is told of it.
func TestNotes_RecordedIsWrittenUp(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	told := a.listens(t, `{"notify_waiting":false}`)
	asked := a.writes(t, map[string]string{"title": "Ship"})
	a.listenBy(t, speechtest.NewService(t), speech.KeepNot)
	n := a.note(t, map[string]any{"text": "Ask Ben."})
	for i, tone := range []float64{300, 400} {
		a.record(t, n.ID, speechtest.Tone(tone, time.Second))
		a.settle(t)
		n = a.readNote(t, n.ID)
		if n.WriteUp.State != notes.Written || !strings.Contains(n.Text, "It was short.") || !strings.Contains(n.Text, "Ask Ben.") || len(n.Proposals) != 1 {
			t.Errorf("after recording %d, the note is %+v", i+1, n)
		}
		if len(*asked) != i+1 || !strings.Contains((*asked)[i], fmt.Sprintf("Tone %.0f.", tone)) {
			t.Errorf("after recording %d, the agent was asked %q", i+1, *asked)
		}
	}
	wantTexts(t, told())
}

// TestNotes_RecordingRefused checks the answers to what cannot be done with a recording.
func TestNotes_RecordingRefused(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	n := a.note(t, map[string]any{})
	at := "/notes/" + n.ID + "/sound"
	wantReply(t, a.do(http.MethodPost, "/notes/not-there/sound", `{"call":false}`), http.StatusNotFound, `"code":"note_not_found"`)
	wantReply(t, a.do(http.MethodPost, at+"/stop", `{}`), http.StatusConflict, `"code":"note_not_recorded"`)
	wantReply(t, a.do(http.MethodPost, at+"/transcribe", ""), http.StatusNotFound, `"code":"note_no_sound"`)
	wantReply(t, a.do(http.MethodDelete, at, ""), http.StatusNotFound, `"code":"note_no_sound"`)
	recording := a.startRecording(t, n.ID, false)
	wantReply(t, a.do(http.MethodPost, at, `{"call":false}`), http.StatusConflict, `"code":"note_being_recorded"`)
	put := func(query, samples string) (code int, answer string) {
		rec := a.do(http.MethodPut, at+"/me?"+query, samples)
		return rec.Code, rec.Body.String()
	}
	for _, c := range []struct {
		query, samples string
		status         int
		code           string
	}{
		{"recording=" + recording, "ab", http.StatusBadRequest, "sound_place_invalid"},
		{"recording=" + recording + "&at=x", "ab", http.StatusBadRequest, "sound_place_invalid"},
		{"recording=" + recording + "&at=0", "abc", http.StatusBadRequest, "sound_place_invalid"},
		{"recording=" + recording + "&at=460800000", "ab", http.StatusUnprocessableEntity, "sound_too_long"},
		{"recording=another&at=0", "ab", http.StatusConflict, "note_not_recorded"},
		{"recording=" + recording + "&at=0", strings.Repeat("a", 2<<20+2), http.StatusRequestEntityTooLarge, "body_too_large"},
	} {
		if status, answer := put(c.query, c.samples); status != c.status || !strings.Contains(answer, `"code":"`+c.code+`"`) {
			t.Errorf("?%s with %d bytes: %d %s, want %d %s", c.query, len(c.samples), status, answer, c.status, c.code)
		}
	}
	wantReply(t, a.do(http.MethodPost, at+"/stop", `{"recording":"another"}`), http.StatusConflict, `"code":"note_not_recorded"`)
	wantReply(t, a.do(http.MethodPost, at+"/stop", `{}`), http.StatusOK, "")
}

// TestNotes_NobodyChosen checks that a recording is kept while nobody is chosen, that it
// can be heard, and that it is written down later.
func TestNotes_NobodyChosen(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.writes(t)
	wantReply(t, a.do(http.MethodGet, "/api/config", ""), http.StatusOK, `"speech":false`)
	n := a.note(t, map[string]any{})
	said := speechtest.Tone(300, time.Second)
	a.record(t, n.ID, said)
	a.settle(t)
	if n := a.readNote(t, n.ID); n.Sound.State != notes.SoundKept || n.Sound.Problem != speech.Nobody || n.Sound.Heard != 0 || n.WriteUp.State != notes.Planned {
		t.Errorf("the note is %+v", n)
	}
	at := "/notes/" + n.ID + "/sound"
	rec := a.do(http.MethodGet, at, "")
	wantReply(t, rec, http.StatusOK, "")
	if got := rec.Body.Bytes(); !slices.Equal(got, append(speech.Header(speech.Rate), said.Bytes()...)) || rec.Header().Get("Content-Type") != "audio/wav" || rec.Header().Get("Accept-Ranges") != "bytes" {
		t.Errorf("the sound has %d bytes, %v", len(got), rec.Header())
	}

	a.listenBy(t, speechtest.NewService(t), speech.KeepNot)
	a.settle(t)
	if n := a.readNote(t, n.ID); !n.Transcript || n.Sound.State != notes.NoSound || n.WriteUp.State != notes.Written {
		t.Errorf("once a service is chosen, the note is %+v", n)
	}
}

// TestNotes_SoundFails checks that a note says why its sound was not written down, and
// that the sound can be deleted then.
func TestNotes_SoundFails(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.listenBy(t, speechtest.NewService(t, http.StatusUnauthorized), speech.KeepNot)
	n := a.note(t, map[string]any{})
	a.record(t, n.ID, speechtest.Tone(300, time.Second))
	a.settle(t)
	if s := a.readNote(t, n.ID).Sound; s.State != notes.SoundFailed || s.Problem != speech.Refused {
		t.Errorf("the sound is %+v", s)
	}
	wantReply(t, a.do(http.MethodDelete, "/notes/"+n.ID+"/sound", ""), http.StatusOK, `"id":"`+n.ID+`"`)
	if n := a.readNote(t, n.ID); n.Sound.State != notes.NoSound || n.Transcript {
		t.Errorf("the note is %+v", n)
	}
	if _, err := os.Stat(filepath.Join(a.config, "data", dataKey(t, a), "notes", n.ID, "sound")); !os.IsNotExist(err) {
		t.Errorf("the sound is still there: %v", err)
	}
}

// TestNotes_SoundAfterRestart checks that a recording goes on after a server was stopped
// in the middle of it, and that the transcript of one that waited comes by itself.
func TestNotes_SoundAfterRestart(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	busy, free := make(chan struct{}), make(chan struct{})
	slow := speechtest.NewService(t)
	slow.Before = func() { close(busy); <-free }
	a.listenBy(t, slow, speech.KeepNot)
	waits, goesOn := a.note(t, map[string]any{"title": "Waits"}), a.note(t, map[string]any{"title": "Goes on"})
	a.record(t, waits.ID, speechtest.Tone(300, time.Second))
	<-busy
	recording := a.startRecording(t, goesOn.ID, false)
	a.sendSound(t, goesOn.ID, recording, "me", 0, speechtest.Tone(400, time.Second))

	a.h.Close()
	close(free)
	a = a.restart(t)
	a.listenBy(t, speechtest.NewService(t), speech.KeepNot)
	a.sendSound(t, goesOn.ID, recording, "me", speech.Rate, speechtest.Tone(500, time.Second))
	waittest.For(t, waitLimit, func() bool { return a.readNote(t, waits.ID).Transcript })
	if s := a.readNote(t, goesOn.ID).Sound; s.State != notes.Recording {
		t.Errorf("the sound is %+v", s)
	}
	wantReply(t, a.do(http.MethodPost, "/notes/"+goesOn.ID+"/sound/stop", body(t, map[string]any{"recording": recording})), http.StatusOK, "")
	a.settle(t)
	wantReply(t, a.do(http.MethodGet, "/notes/"+goesOn.ID+"/transcript", ""), http.StatusOK, `"text":"Tone 450."`)
}

// TestNotes_OneAtATime checks that a second recording waits until the first is written
// down, also when it is in another workspace.
func TestNotes_OneAtATime(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	busy, free := make(chan struct{}, 2), make(chan struct{})
	service := speechtest.NewService(t)
	service.Before = func() { busy <- struct{}{}; <-free }
	a.listenBy(t, service, speech.KeepNot)
	first := a.note(t, map[string]any{})
	a.record(t, first.ID, speechtest.Tone(300, time.Second))
	<-busy

	here := a.ws
	a.ws = a.createWorkspace(t, "Other", t.TempDir()).ID
	second := a.note(t, map[string]any{})
	a.record(t, second.ID, speechtest.Tone(400, time.Second))
	waittest.For(t, waitLimit, func() bool { return len(a.h.PendingBackground()) >= 2 })
	if s := a.readNote(t, second.ID).Sound; s.State != notes.Waiting || len(service.Asked()) != 1 {
		t.Errorf("the second one is %+v, and the service was asked %d times", s, len(service.Asked()))
	}
	close(free)
	a.settle(t)
	if !a.readNote(t, second.ID).Transcript {
		t.Error("the second one has no transcript")
	}
	a.ws = here
	if !a.readNote(t, first.ID).Transcript {
		t.Error("the first one has no transcript")
	}
}

// TestDeleteDueSound checks that sound goes when its time is over, in a workspace that
// nobody has opened.
func TestDeleteDueSound(t *testing.T) {
	t.Parallel()
	a := newManagedAPI(t, t.TempDir())
	a.listenBy(t, speechtest.NewService(t), speech.KeepWeek)
	n := a.note(t, map[string]any{})
	a.record(t, n.ID, speechtest.Tone(300, time.Second))
	a.settle(t)
	until := a.readNote(t, n.ID).Sound.Until
	if until == nil || time.Until(*until) < 6*24*time.Hour {
		t.Fatalf("the sound stays until %v", until)
	}
	folder := filepath.Join(a.config, "data", dataKey(t, a), "notes", n.ID)
	raw, err := os.ReadFile(filepath.Join(folder, "note.json"))
	must(t, err)
	then := []byte(until.Format(time.RFC3339Nano))
	if !bytes.Contains(raw, then) {
		t.Fatalf("note.json has no %s: %s", then, raw)
	}
	a = a.restart(t)
	must(t, os.WriteFile(filepath.Join(folder, "note.json"), bytes.Replace(raw, then, []byte("2026-01-02T03:04:05Z"), 1), 0o600))
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { a.h.DeleteDueSound(ctx); close(done) }()
	waittest.For(t, waitLimit, func() bool {
		_, err := os.Stat(filepath.Join(folder, "sound"))
		return os.IsNotExist(err)
	})
	stop()
	<-done
	if n := a.readNote(t, n.ID); n.Sound.State != notes.NoSound || !n.Transcript {
		t.Errorf("the note is %+v", n)
	}
}
