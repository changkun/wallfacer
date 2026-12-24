// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

import (
	"bytes"
	"encoding/json/v2"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// runTee runs one of the two functions that copy an agent's stdout and append
// a result record. lastMessage is what codex left in its last-message file;
// opencode has no such file. read receives the copied stream. runTee returns
// once the function has returned, and reports the temp folder it was given.
func runTee(t *testing.T, agent, stdout, lastMessage string, read func(*io.PipeReader)) (tmpDir string) {
	t.Helper()
	tmpDir = filepath.Join(t.TempDir(), "run")
	if err := os.Mkdir(tmpDir, 0o755); err != nil {
		t.Fatal(err)
	}
	lastMsgFile := filepath.Join(tmpDir, "last-message.txt")
	if err := os.WriteFile(lastMsgFile, []byte(lastMessage), 0o600); err != nil {
		t.Fatal(err)
	}
	r, w := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		if agent == "codex" {
			teeCodexAndAppendResult(strings.NewReader(stdout), w, lastMsgFile, tmpDir)
			return
		}
		teeOpenCodeAndAppendResult(strings.NewReader(stdout), w)
	}()
	read(r)
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the copying goroutine did not return")
	}
	return tmpDir
}

// teeAll returns the whole copied stream and its last line decoded.
func teeAll(t *testing.T, agent, stdout, lastMessage string) (string, map[string]any) {
	t.Helper()
	var out []byte
	runTee(t, agent, stdout, lastMessage, func(r *io.PipeReader) {
		var err error
		if out, err = io.ReadAll(r); err != nil {
			t.Errorf("read the copied stream: %v", err)
		}
	})
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
	var final map[string]any
	if err := json.Unmarshal(lines[len(lines)-1], &final, jsonopt.Read); err != nil {
		t.Fatalf("the last line is not a record: %v\n%s", err, lines[len(lines)-1])
	}
	return string(out), final
}

// TestEdge_TeeStopsWhenTheReaderCloses closes the read side at each point the
// functions write: before the first line, before its line break, and before
// the appended result. The function returns each time, and codex's temp folder
// is removed.
func TestEdge_TeeStopsWhenTheReaderCloses(t *testing.T) {
	const line = `{"type":"step_start"}`
	for _, agent := range []string{"codex", "opencode"} {
		for name, n := range map[string]int{
			"before the first line":  0,
			"before the line break":  len(line),
			"before the result line": len(line) + 1,
		} {
			t.Run(agent+" "+name, func(t *testing.T) {
				got := make([]byte, n)
				dir := runTee(t, agent, line+"\n", "done", func(r *io.PipeReader) {
					if _, err := io.ReadFull(r, got); err != nil {
						t.Errorf("read %d bytes: %v", n, err)
					}
					_ = r.Close()
				})
				if want := (line + "\n")[:n]; string(got) != want {
					t.Errorf("copied %q, want %q", got, want)
				}
				if _, err := os.Stat(dir); agent == "codex" && !os.IsNotExist(err) {
					t.Errorf("the temp folder is still there: %v", err)
				}
			})
		}
	}
}

// TestEdge_TeeCopiesLinesThatAreNoJSON checks that a line that is not JSON is
// copied as it is and that the records after it still count.
func TestEdge_TeeCopiesLinesThatAreNoJSON(t *testing.T) {
	const noise = "warning: update available"
	out, final := teeAll(t, "codex", noise+"\n"+
		`{"type":"turn.completed","session_id":"s1","usage":{"input_tokens":5,"output_tokens":2,"cache_read_input_tokens":4,"cached_input_tokens":9}}`+"\n",
		"  all done \n")
	if !strings.HasPrefix(out, noise+"\n") {
		t.Errorf("the plain line was not copied: %q", out)
	}
	if final["session_id"] != "s1" || final["result"] != "all done" || final["is_error"] != false {
		t.Errorf("result record = %v, want session s1 with the trimmed last message", final)
	}
	// Codex reports cached tokens under either name; the first one wins.
	if usage, _ := final["usage"].(map[string]any); usage["cache_read_input_tokens"] != float64(4) {
		t.Errorf("usage = %v, want 4 cached tokens", usage)
	}

	out, final = teeAll(t, "opencode", noise+"\n"+`{"type":"text","sessionID":"s2","part":{"text":"hi"}}`+"\n", "")
	if !strings.HasPrefix(out, noise+"\n") {
		t.Errorf("the plain line was not copied: %q", out)
	}
	if final["sessionID"] != "s2" || final["result"] != "hi" || final["is_error"] != false {
		t.Errorf("result record = %v, want session s2 with the text", final)
	}
}

// TestEdge_TeeOpenCodeSessionError checks that a run whose only event is a
// session error ends as an error.
func TestEdge_TeeOpenCodeSessionError(t *testing.T) {
	_, final := teeAll(t, "opencode", `{"type":"error","sessionID":"s3"}`+"\n", "")
	if final["is_error"] != true || final["stop_reason"] != "error_during_execution" || final["sessionID"] != "s3" {
		t.Errorf("result record = %v, want an execution error for session s3", final)
	}
}

// TestEdge_TeeAppendsAResultAfterAnOversizedLine checks that a line above the
// 1 MiB cap does not leave the reader without a result record.
func TestEdge_TeeAppendsAResultAfterAnOversizedLine(t *testing.T) {
	huge := strings.Repeat("x", 1<<20+1) + "\n"
	if _, final := teeAll(t, "codex", `{"session_id":"s4"}`+"\n"+huge, "kept"); final["result"] != "kept" || final["session_id"] != "s4" {
		t.Errorf("codex result record = %v, want the last message of session s4", final)
	}
	if _, final := teeAll(t, "opencode", `{"type":"text","sessionID":"s5","part":{"text":"kept"}}`+"\n"+huge, ""); final["result"] != "kept" || final["sessionID"] != "s5" {
		t.Errorf("opencode result record = %v, want the text of session s5", final)
	}
}
