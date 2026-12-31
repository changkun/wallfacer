// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import (
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/notes"
	"latere.ai/x/wallfacer/internal/pkg/folderlock"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/speech/speechtest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
)

// A speechConsole is a console that shows who writes down what is said.
type speechConsole struct {
	http.Handler
	dir string // of the settings
}

func newSpeechConsole(t *testing.T) *speechConsole {
	t.Helper()
	e := edgeOver(t, t.TempDir())
	c := &speechConsole{dir: t.TempDir()}
	envFile := filepath.Join(c.dir, ".env")
	writeFile(t, envFile, "")
	e.speech = speechRoutes{speech.New(filepath.Join(c.dir, "recording.json"), envconfig.Secret{EnvFile: envFile, Name: "speech-service"}, filepath.Join(c.dir, "tmp"))}
	c.Handler = routes(e)
	return c
}

func (c *speechConsole) ask(t *testing.T, method, path, body string) (status int, answer string) {
	t.Helper()
	rec := httptest.NewRecorder()
	c.ServeHTTP(rec, httptest.NewRequest(method, "/api/speech"+path, strings.NewReader(body)))
	return rec.Code, rec.Body.String()
}

// settings sends a request that has to work, and returns what the console shows then.
func (c *speechConsole) settings(t *testing.T, method, path, body string) speechSettings {
	t.Helper()
	status, answer := c.ask(t, method, path, body)
	var s speechSettings
	if err := json.Unmarshal([]byte(answer), &s, jsonopt.Read); status != http.StatusOK || err != nil {
		t.Fatalf("%s %s: %d %s, %v", method, path, status, answer, err)
	}
	return s
}

func (c *speechConsole) wantRefusal(t *testing.T, method, path, body string, status int, code string) {
	t.Helper()
	if got, answer := c.ask(t, method, path, body); got != status || !strings.Contains(answer, `"`+code+`"`) {
		t.Errorf("%s %s %.80s: got %d %s, want %d %s", method, path, body, got, answer, status, code)
	}
}

// TestSpeech_Service chooses a service, and checks that its key is kept as a secret and is
// in no answer.
func TestSpeech_Service(t *testing.T) {
	t.Parallel()
	const key = "sk-a-secret"
	c := newSpeechConsole(t)
	service := speechtest.NewService(t)
	if s := c.settings(t, http.MethodGet, "", ""); s.By != speech.ByNobody || s.Keep != speech.KeepNot || s.Problem != speech.Nobody || s.Program.Models == nil || s.Service != (speechService{}) {
		t.Errorf("got %+v before anything is chosen", s)
	}
	if s := c.settings(t, http.MethodPatch, "", `{"by":"service","keep":"week"}`); s.By != speech.ByService || s.Keep != speech.KeepWeek || s.Problem != speech.NoAddress {
		t.Errorf("got %+v without an address", s)
	}
	_, answer := c.ask(t, http.MethodPut, "/service", `{"address":"`+service.URL+`/v1","model":"m","key":"`+key+`"}`)
	if strings.Contains(answer, key) {
		t.Errorf("the answer has the key: %s", answer)
	}
	s := c.settings(t, http.MethodPut, "/service", `{"address":"`+service.URL+`","model":"m2"}`)
	if s.Service != (speechService{Address: service.URL, Model: "m2", HasKey: true}) || s.Problem != "" || s.Keep != speech.KeepWeek {
		t.Errorf("got %+v", s)
	}
	if info, err := os.Stat(filepath.Join(c.dir, "speech-service.secret")); err != nil || info.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("the key is not kept as a secret: %v, %v", info, err)
	}
	for _, file := range []string{".env", "recording.json"} {
		if raw, err := os.ReadFile(filepath.Join(c.dir, file)); err != nil || strings.Contains(string(raw), key) {
			t.Errorf("%s: %v, %s", file, err, raw)
		}
	}

	c.wantRefusal(t, http.MethodPut, "/service", `{"address":"http://10.0.0.1","model":"m"}`, http.StatusUnprocessableEntity, "speech_address_invalid")
	c.wantRefusal(t, http.MethodPut, "/service", `{"address":"`+service.URL+`","model":""}`, http.StatusUnprocessableEntity, "speech_model_missing")
	if s = c.settings(t, http.MethodDelete, "/service", ""); s.By != speech.ByNobody || s.Service != (speechService{}) {
		t.Errorf("got %+v after it is forgotten", s)
	}
}

func TestSpeech_Program(t *testing.T) {
	t.Parallel()
	c := newSpeechConsole(t)
	program, model := filepath.Join(c.dir, "bin", "whisper-cli"), filepath.Join(c.dir, "share", "whisper-cpp", "ggml-small.bin")
	writeFile(t, program, "")
	writeFile(t, model, "1234")
	body, err := json.Marshal(map[string]string{"by": "program", "program": program, "language": "de"}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	s := c.settings(t, http.MethodPatch, "", string(body))
	if len(s.Program.Models) != 1 || s.Program.Models[0].Name != "small" || s.Program.Models[0].Size != 4 || s.Problem != speech.NoModel || s.Language != "de" {
		t.Fatalf("got %+v", s)
	}
	body, err = json.Marshal(map[string]string{"model": s.Program.Models[0].Path}, jsonopt.Write)
	if err != nil {
		t.Fatal(err)
	}
	if s = c.settings(t, http.MethodPatch, "", string(body)); s.Problem != "" || s.Program.Path != program || s.By != speech.ByProgram {
		t.Errorf("got %+v", s)
	}
	for body, code := range map[string]string{
		`{"by":"somebody"}`: "speech_choice_invalid", `{"keep":"ever"}`: "speech_choice_invalid", `{"language":"Klingon"}`: "speech_language_invalid",
		`{"program":"whisper-cli"}`: "speech_no_program", `{"model":"ggml-small.bin"}`: "speech_no_model",
	} {
		c.wantRefusal(t, http.MethodPatch, "", body, http.StatusUnprocessableEntity, code)
	}
	writeFile(t, filepath.Join(c.dir, "speech-service.secret"), "{")
	c.wantRefusal(t, http.MethodGet, "", "", http.StatusInternalServerError, "speech_not_read")
}

// TestSpeech_Dictate checks what somebody gets who speaks in place of typing.
func TestSpeech_Dictate(t *testing.T) {
	t.Parallel()
	c := newSpeechConsole(t)
	said := string(speechtest.Tone(300, time.Second).Bytes())
	c.wantRefusal(t, http.MethodPost, "", said, http.StatusConflict, "dictation_nobody")
	service := speechtest.NewService(t, 200, 401, 404, 429, 500, 400)
	c.settings(t, http.MethodPut, "/service", `{"address":"`+service.URL+`","model":"m"}`)
	c.settings(t, http.MethodPatch, "", `{"by":"service"}`)
	if status, answer := c.ask(t, http.MethodPost, "", said); status != http.StatusOK || strings.TrimSpace(answer) != `{"text":"Tone 300."}` {
		t.Errorf("got %d %s", status, answer)
	}
	for _, want := range []struct {
		status int
		code   string
	}{
		{http.StatusUnprocessableEntity, "dictation_refused"}, {http.StatusUnprocessableEntity, "dictation_not_there"}, {http.StatusTooManyRequests, "dictation_limited"},
		{http.StatusBadGateway, "dictation_unreachable"}, {http.StatusUnprocessableEntity, "dictation_unfit"},
	} {
		c.wantRefusal(t, http.MethodPost, "", said, want.status, want.code)
	}
	c.wantRefusal(t, http.MethodPost, "", string(speechtest.Quiet(time.Second).Bytes()), http.StatusUnprocessableEntity, "dictation_silent")
	c.wantRefusal(t, http.MethodPost, "", string(speechtest.Quiet(6*time.Minute).Bytes()), http.StatusRequestEntityTooLarge, "body_too_large")
	if asked := len(service.Asked()); asked != 6 {
		t.Errorf("the service was asked %d times", asked)
	}
}

// TestDictationFailures checks that there is an answer for each problem.
func TestDictationFailures(t *testing.T) {
	for _, p := range []speech.Problem{
		speech.Nobody, speech.NoProgram, speech.NoModel, speech.NoAddress, speech.Unreachable, speech.Refused, speech.NotThere,
		speech.Limited, speech.Unfit, speech.TookLong, speech.Silent, speech.Failed,
	} {
		if dictationFailures[p].Code() == "" {
			t.Errorf("no answer for %s", p)
		}
	}
}

// TestStart_Speech checks that a server starts with what the person chose, that its notes
// know of it, that it removes sound which another one left when it was killed, and the
// sound of a note whose time is over.
func TestStart_Speech(t *testing.T) {
	dir := t.TempDir()
	left := filepath.Join(dir, "tmp", "1-left", "speech", "piece-1", "sound.wav")
	writeFile(t, left, "RIFF")
	writeFile(t, filepath.Join(dir, "tmp", "1-left", folderlock.Name), "")
	writeFile(t, filepath.Join(dir, "recording.json"), `{"by":"service","keep":"month"}`)
	writeFile(t, filepath.Join(dir, "workspaces.json"), `[{"id":"one","folders":[],"dormant":true,"data_key":"key"}]`)
	over := oldSound(t, filepath.Join(dir, "data", "key"))
	writeFile(t, filepath.Join(dir, ".env"), "")
	sc := startServer(t, dir, ServerConfig{LogFormat: "text", Addr: "127.0.0.1:0", DataDir: filepath.Join(dir, "data"), EnvFile: filepath.Join(dir, ".env")}, testFS(t), testFS(t))
	defer sc.Shutdown()
	if _, err := os.Stat(left); !os.IsNotExist(err) {
		t.Errorf("the sound is still there: %v", err)
	}
	for path, want := range map[string]string{"/api/speech": `"keep":"month"`, "/api/config": `"speech":true`} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+ReadServerAPIKey(dir))
		wantResponse(t, serve(sc, req), http.StatusOK, want)
	}
	testwait.For(t, func() bool {
		_, err := os.Stat(over)
		return os.IsNotExist(err)
	})
}

// oldSound makes a note in the data of a workspace whose sound should be gone since
// January, and returns the folder of the sound.
func oldSound(t *testing.T, data string) string {
	t.Helper()
	folder := notes.Of(data)
	n, err := folder.Create(notes.New{})
	if err != nil {
		t.Fatal(err)
	}
	_, recording, err := folder.Record(n.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := folder.AddSound(n.ID, recording, notes.Me, 0, speechtest.Tone(300, time.Second).Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := folder.EndRecording(n.ID, recording); err != nil {
		t.Fatal(err)
	}
	if _, err := folder.Hear(t.Context(), n.ID, &speechtest.Ear{}, speech.Hint{}, speech.KeepWeek); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(data, "notes", n.ID, "note.json")
	raw, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	until := regexp.MustCompile(`"until":\s*"[^"]+"`)
	if !until.Match(raw) {
		t.Fatalf("the sound has no end: %s", raw)
	}
	writeFile(t, record, until.ReplaceAllString(string(raw), `"until":"2026-01-02T03:04:05Z"`))
	return filepath.Join(data, "notes", n.ID, "sound")
}
