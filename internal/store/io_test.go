// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Tests for io.go: SaveTurnOutput and atomic persistence helpers.
package store

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func TestSaveTurnOutput_StdoutOnly(t *testing.T) {
	dir := t.TempDir()
	s, _ := newTestFileStore(t, dir)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p"})

	stdout := []byte(`{"hello":"world"}`)
	if err := s.SaveTurnOutput(bg(), task.ID, 1, TurnOutput{Stdout: stdout}); err != nil {
		t.Fatalf("SaveTurnOutput: %v", err)
	}

	outPath := filepath.Join(filepath.Join(s.DataDir(), task.ID.String(), "outputs"), "turn-0001.json")
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read stdout file: %v", err)
	}
	if string(data) != `{"hello":"world"}` {
		t.Errorf("stdout data = %q", data)
	}

	// No stderr file when stderr is nil/empty.
	stderrPath := filepath.Join(filepath.Join(s.DataDir(), task.ID.String(), "outputs"), "turn-0001.stderr.txt")
	if _, err := os.Stat(stderrPath); !os.IsNotExist(err) {
		t.Error("stderr file should not exist when stderr is empty")
	}
}

func TestSaveTurnOutput_WithStderr(t *testing.T) {
	dir := t.TempDir()
	s, _ := newTestFileStore(t, dir)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p"})

	if err := s.SaveTurnOutput(bg(), task.ID, 2, TurnOutput{Stdout: []byte("stdout"), Stderr: []byte("error output")}); err != nil {
		t.Fatalf("SaveTurnOutput: %v", err)
	}

	stderrPath := filepath.Join(filepath.Join(s.DataDir(), task.ID.String(), "outputs"), "turn-0002.stderr.txt")
	data, err := os.ReadFile(stderrPath)
	if err != nil {
		t.Fatalf("read stderr file: %v", err)
	}
	if string(data) != "error output" {
		t.Errorf("stderr data = %q, want 'error output'", data)
	}
}

// buildNDJSON builds n lines of valid NDJSON each exactly lineSize bytes long
// (including the terminating newline). Each line is a JSON object: {"i":<n>,"p":"<padding>"}.
func buildNDJSON(n, lineSize int) []byte {
	var buf bytes.Buffer
	for i := range n {
		// Build a line of exactly lineSize bytes.
		// The minimum object without padding is: {"i":0,"p":""}\n = 14 bytes for i<10.
		prefix := `{"i":` + string(rune('0'+i%10)) + `,"p":"`
		suffix := "\"}\n"
		padLen := max(lineSize-len(prefix)-len(suffix), 0)
		buf.WriteString(prefix)
		buf.WriteString(strings.Repeat("x", padLen))
		buf.WriteString(suffix)
	}
	return buf.Bytes()
}

func TestSaveTurnOutput_Truncation(t *testing.T) {
	const limit = 1024
	const turn = 7

	dir := t.TempDir()
	s, err := newTestFileStore(t, dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	// Override the default limit with a small test value.
	s.maxTurnOutputBytes = limit

	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "trunctest"})

	// Build ~4 KB of valid NDJSON (8 lines of 512 bytes each).
	const lineSize = 512
	const numLines = 8
	stdout := buildNDJSON(numLines, lineSize)
	if len(stdout) != numLines*lineSize {
		t.Fatalf("expected %d bytes of NDJSON, got %d", numLines*lineSize, len(stdout))
	}

	if err := s.SaveTurnOutput(bg(), task.ID, turn, TurnOutput{Stdout: stdout}); err != nil {
		t.Fatalf("SaveTurnOutput: %v", err)
	}

	// --- File size assertions ---
	outPath := filepath.Join(filepath.Join(s.DataDir(), task.ID.String(), "outputs"), "turn-0007.json")
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output file: %v", err)
	}

	// sentinel is about 80 bytes; allow generous overhead.
	const sentinelOverhead = 200
	if len(data) > limit+sentinelOverhead {
		t.Errorf("truncated file too large: got %d bytes, want ≤ %d", len(data), limit+sentinelOverhead)
	}

	// --- NDJSON validity: every non-empty line must parse as JSON ---
	scanner := bufio.NewScanner(bytes.NewReader(data))
	var lastLine string
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		if !jsontext.Value([]byte(line)).IsValid(jsonopt.Read) {
			t.Errorf("invalid NDJSON line: %q", line)
		}
		lastLine = line
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scanner error: %v", err)
	}

	// --- Last line must be the truncation_notice sentinel ---
	var sentinel struct {
		Type        string `json:"type"`
		Subtype     string `json:"subtype"`
		TotalBytes  int    `json:"total_bytes"`
		TruncatedAt int    `json:"truncated_at"`
	}
	if err := json.Unmarshal([]byte(lastLine), &sentinel, jsonopt.Read); err != nil {
		t.Fatalf("last line is not valid JSON: %v — line: %q", err, lastLine)
	}
	if sentinel.Type != "system" {
		t.Errorf("sentinel type = %q, want %q", sentinel.Type, "system")
	}
	if sentinel.Subtype != "truncation_notice" {
		t.Errorf("sentinel subtype = %q, want %q", sentinel.Subtype, "truncation_notice")
	}
	if sentinel.TotalBytes != len(stdout) {
		t.Errorf("sentinel total_bytes = %d, want %d", sentinel.TotalBytes, len(stdout))
	}

	// --- TruncatedTurns must record the turn ---
	updated, err := s.GetTask(bg(), task.ID)
	if err != nil {
		t.Fatalf("GetTask: %v", err)
	}
	found := slices.Contains(updated.TruncatedTurns, turn)
	if !found {
		t.Errorf("TruncatedTurns = %v, want to contain turn %d", updated.TruncatedTurns, turn)
	}
}

func TestSaveTurnOutput_NoTruncationUnderLimit(t *testing.T) {
	dir := t.TempDir()
	s, _ := newTestFileStore(t, dir)
	s.maxTurnOutputBytes = 4096

	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p"})
	stdout := []byte(`{"type":"result","value":"small"}` + "\n")

	if err := s.SaveTurnOutput(bg(), task.ID, 1, TurnOutput{Stdout: stdout}); err != nil {
		t.Fatalf("SaveTurnOutput: %v", err)
	}

	outPath := filepath.Join(filepath.Join(s.DataDir(), task.ID.String(), "outputs"), "turn-0001.json")
	data, _ := os.ReadFile(outPath)
	if string(data) != string(stdout) {
		t.Errorf("data was unexpectedly modified: got %q, want %q", data, stdout)
	}

	task2, _ := s.GetTask(bg(), task.ID)
	if len(task2.TruncatedTurns) != 0 {
		t.Errorf("TruncatedTurns should be empty, got %v", task2.TruncatedTurns)
	}
}

func TestSaveTurnOutput_UnlimitedWhenZero(t *testing.T) {
	dir := t.TempDir()
	s, _ := newTestFileStore(t, dir)
	s.maxTurnOutputBytes = 0 // 0 = unlimited

	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "p"})
	// Build 2 KB of data.
	big := bytes.Repeat([]byte(`{"x":1}`+"\n"), 300)

	if err := s.SaveTurnOutput(bg(), task.ID, 1, TurnOutput{Stdout: big}); err != nil {
		t.Fatalf("SaveTurnOutput: %v", err)
	}

	outPath := filepath.Join(filepath.Join(s.DataDir(), task.ID.String(), "outputs"), "turn-0001.json")
	data, _ := os.ReadFile(outPath)
	if len(data) != len(big) {
		t.Errorf("expected %d bytes unchanged, got %d", len(big), len(data))
	}
}

func TestSaveTurnOutput_StderrTruncation(t *testing.T) {
	s := newTestStore(t)
	task, _ := s.CreateTaskWithOptions(bg(), TaskCreateOptions{Prompt: "stderr trunc"})
	s.maxTurnOutputBytes = 50
	largeStderr := make([]byte, 100)
	for i := range largeStderr {
		if i%20 == 19 {
			largeStderr[i] = '\n'
		} else {
			largeStderr[i] = 'e'
		}
	}
	if err := s.SaveTurnOutput(bg(), task.ID, 1, TurnOutput{Stdout: []byte("ok"), Stderr: largeStderr}); err != nil {
		t.Fatalf("SaveTurnOutput: %v", err)
	}
	got, _ := s.GetTask(bg(), task.ID)
	if len(got.TruncatedTurns) == 0 {
		t.Error("expected TruncatedTurns from stderr truncation")
	}
}

func TestTruncateTurnData_NoNewline(t *testing.T) {
	s := newTestStore(t)
	s.maxTurnOutputBytes = 10
	result, originalLen := s.truncateTurnData([]byte("abcdefghijklmnop"))
	if originalLen != 16 {
		t.Errorf("originalLen = %d, want 16", originalLen)
	}
	if len(result) == 0 {
		t.Error("expected non-empty result")
	}
}
