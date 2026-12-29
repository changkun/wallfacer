// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package migrate

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/foldercopy"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
)

// convertHistory makes messages of what people have written to a task. Each event has a file
// of its own, or a line in one for all.
func (c *conversion) convertHistory(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		file := filepath.Join(dir, e.Name())
		switch filepath.Ext(file) {
		case ".ndjson":
			err = c.aside.replaceLines(file, convertEvent)
		case ".json":
			err = c.aside.replaceRecord(file, convertEvent)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func convertEvent(raw []byte) (*record, error) {
	if !bytes.Contains(raw, []byte(`"feedback"`)) {
		return &record{}, nil
	}
	var was struct {
		Type string         `json:"event_type"`
		At   any            `json:"created_at"`
		By   string         `json:"actor_sub"`
		Data jsontext.Value `json:"data"`
	}
	r, err := parse(raw, &was)
	if err != nil || was.Type != "feedback" {
		return r, err
	}
	var said struct {
		Text string `json:"message"`
	}
	if err := json.Unmarshal(was.Data, &said, jsonopt.Read); err != nil {
		return nil, err
	}
	from := map[string]string{"kind": "person"}
	if was.By != "" {
		from["person"] = was.By
	}
	r.set("event_type", "message")
	r.set("data", map[string]any{"id": uuid.NewString(), "from": from, "text": said.Text, "sent": was.At})
	return r, nil
}

var outputFile = regexp.MustCompile(`^turn-(\d+)\.json$`)

// cutLine marks the line at which an output that was too long ends.
const cutLine = `"subtype":"truncation_notice"`

// listEvents lists, beside the output of each turn of a task, what its agent did.
func listEvents(dir string, program harness.ID) error {
	outputs := filepath.Join(dir, "outputs")
	entries, err := os.ReadDir(outputs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var ran map[int]harness.ID
	for _, e := range entries {
		turn := outputFile.FindStringSubmatch(e.Name())
		if turn == nil {
			continue
		}
		events := filepath.Join(outputs, "turn-"+turn[1]+".events.jsonl")
		if _, err := os.Stat(events); !errors.Is(err, fs.ErrNotExist) {
			if err != nil {
				return err
			}
			continue
		}
		if ran == nil {
			ran = programsOf(filepath.Join(dir, "turn-usage.jsonl"))
		}
		printed, err := wholefile.Read(filepath.Join(outputs, e.Name()))
		if err != nil {
			return err
		}
		number, _ := strconv.Atoi(turn[1]) // they are digits
		of := program
		if ran[number] != "" {
			of = ran[number]
		}
		if err := wholefile.Write(events, eventsOfTurn(of, printed), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func eventsOfTurn(program harness.ID, printed []byte) []byte {
	var events bytes.Buffer
	agent := harness.Listen(program, &events)
	_, _ = agent.Write(printed) // a listener takes everything
	agent.End()
	for line := range bytes.Lines(printed) {
		if bytes.Contains(line, []byte(cutLine)) {
			events.Write(line)
		}
	}
	return events.Bytes()
}

// programsOf returns which program ran in each turn of a task, as far as its accounts say. The
// person could choose another one between two turns.
func programsOf(file string) map[int]harness.ID {
	ran := map[int]harness.ID{}
	raw, err := wholefile.Read(file)
	if err != nil {
		return ran // the task says which one it has
	}
	for line := range bytes.Lines(raw) {
		var used struct {
			Turn     int    `json:"turn"`
			Program  string `json:"sandbox"`
			Activity string `json:"sub_agent"`
		}
		if json.Unmarshal(line, &used, jsonopt.Read) != nil {
			continue
		}
		switch id, ok := harness.ParseID(used.Program); used.Activity {
		case "", "implementation", "testing", "test": // others have no turn of their own
			if ok {
				ran[used.Turn] = id
			}
		}
	}
	return ran
}

// recordCopy writes down what a copy of a folder without git was made from, where it does not
// say so. A copy that is damaged is no reason not to start: its task says so when its work is
// brought back.
func recordCopy(dir string) {
	if !foldercopy.Is(dir) || foldercopy.IsRecorded(dir) {
		return
	}
	if err := recordFirst(dir); err != nil {
		logger.Main.Warn("it is not known what a copy of a folder was made from", "copy", dir, "error", err)
	}
}

// recordFirst takes the first commit of a copy for its origin. It is checked out beside the
// copy, so that its files have the form that the ones of the copy had.
func recordFirst(dir string) error {
	first, err := foldercopy.FirstCommit(context.Background(), dir)
	if err != nil {
		return err
	}
	was := dir + "-was"
	if err := cmdexec.Git(dir, "worktree", "add", "--force", "--detach", was, first).Run(); err != nil {
		return fmt.Errorf("check out the first commit: %w", err)
	}
	return errors.Join(foldercopy.Record(dir, was), cmdexec.Git(dir, "worktree", "remove", "--force", was).Run())
}
