// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speechtest

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/speech"
)

// The program of a test is the stand-in for whisper-cli as well, so that there is one
// on each system. It is when these variables are set.
const (
	doesVar = "WALLFACER_TEST_WHISPER"
	saysVar = "WALLFACER_TEST_WHISPER_CALLS"
)

// What a stand-in does.
const (
	Listens = "listens" // writes down the tones
	Fails   = "fails"
	Hangs   = "hangs"  // until it is stopped
	Silent  = "silent" // ends well and writes no file, as for an option that it does not know
	Dreams  = "dreams" // writes what models write for sounds
)

// Main belongs at the beginning of TestMain. It does not return in a process that was
// started as whisper-cli.
func Main() {
	does := os.Getenv(doesVar)
	if does == "" {
		return
	}
	if calls := os.Getenv(saysVar); calls != "" {
		f, err := os.OpenFile(calls, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintln(f, strings.Join(os.Args[1:], "\x1f"))
			_ = f.Close()
		}
	}
	os.Exit(whisper(does, os.Args[1:]))
}

func whisper(does string, args []string) int {
	after := func(flag string) string {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	var lines []speech.Line
	switch does {
	case Fails:
		_, _ = fmt.Fprintln(os.Stderr, "failed to initialize whisper context")
		return 3
	case Silent:
		return 0
	case Hangs:
		time.Sleep(time.Hour)
	case Dreams:
		lines = []speech.Line{{Text: " [BLANK_AUDIO]"}, {At: time.Second, Text: " (soft music)"}, {At: 2 * time.Second, Text: " ♪♪"}}
	default:
		raw, err := os.ReadFile(after("-f"))
		if err != nil || len(raw) < speech.HeaderSize || string(raw[:4]) != "RIFF" {
			_, _ = fmt.Fprintln(os.Stderr, "failed to read audio file")
			return 2
		}
		lines = heard(speech.WaveOf(raw[speech.HeaderSize:]))
	}
	type segment struct {
		Offsets struct {
			From int64 `json:"from"`
			To   int64 `json:"to"`
		} `json:"offsets"`
		Text string `json:"text"`
	}
	segments := make([]segment, len(lines))
	for i, l := range lines {
		segments[i].Offsets.From, segments[i].Text = l.At.Milliseconds(), l.Text
	}
	answer, err := json.Marshal(map[string]any{"systeminfo": "stand-in", "transcription": segments}, jsonopt.Write)
	if err != nil || os.WriteFile(after("-of")+".json", answer, 0o600) != nil {
		return 1
	}
	return 0
}

// A Program is a stand-in for whisper-cli.
type Program struct {
	Path, Model string
	calls       string
}

// Whisper makes one that does what is said. The TestMain of the package calls Main.
func Whisper(t testing.TB, does string) Program {
	t.Helper()
	t.Setenv(doesVar, does)
	dir := t.TempDir()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p := Program{Path: path, Model: filepath.Join(dir, "ggml-tiny.bin"), calls: filepath.Join(dir, "calls")}
	t.Setenv(saysVar, p.calls)
	if err := os.WriteFile(p.Model, []byte("model"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// Calls returns the options of each time that it was started.
func (p Program) Calls(t testing.TB) [][]string {
	t.Helper()
	raw, err := os.ReadFile(p.calls)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	for line := range strings.Lines(string(raw)) {
		calls = append(calls, strings.Split(strings.TrimSuffix(line, "\n"), "\x1f"))
	}
	return calls
}

// A Service is a stand-in for a service that writes down what is said.
type Service struct {
	*httptest.Server

	// Before is called before each answer, when the test has set it.
	Before func()

	mu       sync.Mutex
	statuses []int
	asked    []Request
}

// A Request is what a service was asked.
type Request struct {
	Key    string
	Fields map[string]string
	Sound  speech.Wave
}

// NewService starts one that answers with the tones it hears. The first answers have
// the statuses; 200 is one that is right.
func NewService(t testing.TB, statuses ...int) *Service {
	t.Helper()
	s := &Service{statuses: statuses}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/audio/transcriptions", s.answer)
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *Service) answer(w http.ResponseWriter, r *http.Request) {
	req := Request{Key: r.Header.Get("Authorization"), Fields: map[string]string{}}
	parts, err := r.MultipartReader()
	for err == nil {
		part, next := parts.NextPart()
		if next != nil {
			break
		}
		content, _ := io.ReadAll(part)
		if part.FormName() == "file" {
			req.Sound = speech.WaveOf(content[speech.HeaderSize:])
			continue
		}
		req.Fields[part.FormName()] = string(content)
	}
	s.mu.Lock()
	s.asked = append(s.asked, req)
	before := s.Before
	status := http.StatusOK
	if len(s.statuses) > 0 {
		status, s.statuses = s.statuses[0], s.statuses[1:]
	}
	s.mu.Unlock()
	if before != nil {
		before()
	}
	if status != http.StatusOK {
		http.Error(w, `{"error":{"message":"no, `+req.Key+`"}}`, status)
		return
	}
	_ = json.MarshalWrite(w, map[string]string{"text": textOf(heard(req.Sound))}, jsonopt.Write)
}

// Asked returns what it was asked until now.
func (s *Service) Asked() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.asked)
}

// A Keeper keeps a secret in memory.
type Keeper struct{ value string }

// Load returns the value.
func (k *Keeper) Load() (string, error) { return k.value, nil }

// Save keeps the value.
func (k *Keeper) Save(value string) error { k.value = value; return nil }

// Delete forgets the value.
func (k *Keeper) Delete() error { k.value = ""; return nil }
