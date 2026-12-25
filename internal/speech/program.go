// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package speech

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/procgroup"
)

// ProgramName is the program of whisper.cpp that writes down what is in a file.
const ProgramName = "whisper-cli"

// A program is whisper-cli. Nothing that it hears leaves this computer.
type program struct {
	path  string
	model string // the file
	dir   string // for the pieces of sound while it reads them
}

// listening is held by the program that is at work. A model takes all of the memory and
// of the processor that it gets, so a second one would only make both slow.
var listening = make(chan struct{}, 1)

func (p program) Timed() bool { return true }

func (p program) Listen(ctx context.Context, sound Wave, hint Hint) ([]Line, error) {
	select {
	case listening <- struct{}{}:
		defer func() { <-listening }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	if err := os.MkdirAll(p.dir, 0o700); err != nil {
		return nil, fmt.Errorf("speech: make a folder for the sound: %w", err)
	}
	dir, err := os.MkdirTemp(p.dir, "piece-")
	if err != nil {
		return nil, fmt.Errorf("speech: make a folder for the sound: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }() // New does it once more at the next start
	file, answer := filepath.Join(dir, "sound.wav"), filepath.Join(dir, "said")
	if err := os.WriteFile(file, sound.file(), 0o600); err != nil {
		return nil, fmt.Errorf("speech: write the sound: %w", err)
	}
	args := []string{"-m", p.model, "-f", file, "-l", "auto", "-oj", "-of", answer, "-np"}
	if hint.Language != "" {
		args[5] = hint.Language
	}
	if words := asPrompt(hint.Words); words != "" {
		args = append(args, "--prompt", words)
	}
	if err := p.run(ctx, sound.Length(), args); err != nil {
		return nil, err
	}
	return readAnswer(answer + ".json")
}

// run starts the program and waits until it is done. Ten times the length of the sound
// is much for the largest model on a computer without a graphics card.
func (p program) run(ctx context.Context, length time.Duration, args []string) error {
	limited, cancel := context.WithTimeout(ctx, 2*time.Minute+10*length)
	defer cancel()
	cmd := exec.CommandContext(limited, p.path, args...)
	procgroup.Configure(cmd)
	cmd.WaitDelay = 5 * time.Second
	var says bytes.Buffer // stdout has what was said, which belongs in no log
	cmd.Stderr = &says
	err := cmd.Run()
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return ctx.Err()
	case limited.Err() != nil:
		return problem(TookLong, "%s took too long for %s of sound", ProgramName, length)
	case cmd.Process == nil:
		return problem(NoProgram, "start %s: %w", ProgramName, err)
	}
	return problem(Failed, "%s: %w: %s", ProgramName, err, sanitize.Truncate(strings.TrimSpace(says.String()), 500))
}

// readAnswer reads the file with what was said. Its times are in milliseconds.
func readAnswer(file string) ([]Line, error) {
	raw, err := os.ReadFile(file)
	if err != nil {
		// It ends without an error when it does not know an option.
		return nil, problem(Failed, "%s wrote no answer: %w", ProgramName, err)
	}
	var answer struct {
		Transcription []struct {
			Offsets struct {
				From int64 `json:"from"`
			} `json:"offsets"`
			Text string `json:"text"`
		} `json:"transcription"`
	}
	if err := json.Unmarshal(raw, &answer, jsonopt.Read); err != nil {
		return nil, problem(Failed, "read the answer of %s: %w", ProgramName, err)
	}
	lines := make([]Line, len(answer.Transcription))
	for i, t := range answer.Transcription {
		lines[i] = Line{At: time.Duration(t.Offsets.From) * time.Millisecond, Text: t.Text}
	}
	return lines, nil
}
