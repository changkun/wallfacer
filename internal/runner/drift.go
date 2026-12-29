// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/material"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
)

// driftDeadline is how long an agent has to compare a spec with a change of any length.
const driftDeadline = 5 * time.Minute

// AssessDrift asks an agent to compare a spec with the changes of a task in a folder. It needs
// the whole spec, to judge each criterion, and looks up in a long diff what it needs. The
// drift_level in the verdict is the agent's opinion; the server computes the
// level that counts with spec.ClassifyDrift.
func (r *Runner) AssessDrift(ctx context.Context, folder, specBody string, affects, changedFiles []string, diff string) (spec.DriftVerdict, error) {
	ctx, cancel := context.WithTimeout(ctx, driftDeadline)
	defer cancel()

	files, remove := r.material()
	defer remove()
	changes, err := files.Tell(material.Piece{Name: "changes.diff", Text: diff})
	if err != nil {
		return spec.DriftVerdict{}, err
	}
	prompt := r.promptsMgr.DriftAssessment(prompts.DriftData{
		SpecBody:     specBody,
		Affects:      strings.Join(affects, "\n"),
		ChangedFiles: strings.Join(changedFiles, "\n"),
		Diff:         changes,
	})
	run := agentRun{
		role:   "drift",
		prompt: prompt, folders: []string{folder},
		labels: map[string]string{"wallfacer.task.activity": "drift_assessment"},
	}
	run.readFrom(files)
	out, err := r.ask(ctx, harness.Choice{}, run)
	if err != nil {
		return spec.DriftVerdict{}, err
	}
	return parseDriftVerdict(out.Answer)
}

// parseDriftVerdict extracts a DriftVerdict JSON object from agent output,
// tolerating surrounding prose or a code fence the agent may emit despite the
// instruction not to.
func parseDriftVerdict(raw string) (spec.DriftVerdict, error) {
	s := strings.TrimSpace(raw)
	if i := strings.Index(s, "```"); i >= 0 {
		s = s[i+3:]
		if nl := strings.IndexByte(s, '\n'); nl >= 0 {
			s = s[nl+1:]
		}
		if j := strings.LastIndex(s, "```"); j >= 0 {
			s = s[:j]
		}
	}
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start < 0 || end < start {
		return spec.DriftVerdict{}, fmt.Errorf("no JSON object in drift output: %s", sanitize.Truncate(raw, 200))
	}
	var v spec.DriftVerdict
	if err := json.Unmarshal([]byte(s[start:end+1]), &v, jsonopt.Read); err != nil {
		return spec.DriftVerdict{}, fmt.Errorf("parse drift verdict: %w", err)
	}
	return v, nil
}
