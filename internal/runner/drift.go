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
	"latere.ai/x/wallfacer/internal/store"
)

// driftDeadline is how long an agent has to compare a spec with a change of any length.
const driftDeadline = 5 * time.Minute

// AssessDrift implements [spec.DriftTester]. The agent gets the whole spec, to judge each
// criterion, and looks up in a long diff what it needs. The drift_level in the verdict is its
// opinion; the level that counts is that of spec.ClassifyDrift. It is part of the work on the
// task, and so is what it uses.
func (r *Runner) AssessDrift(ctx context.Context, in spec.DriftTestInput) (spec.DriftVerdict, error) {
	ctx, cancel := context.WithTimeout(ctx, driftDeadline)
	defer cancel()

	files, remove := r.material()
	defer remove()
	changes, err := files.Tell(material.Piece{Name: "changes.diff", Text: in.Diff})
	if err != nil {
		return spec.DriftVerdict{}, err
	}
	prompt := r.promptsMgr.DriftAssessment(prompts.DriftData{
		SpecBody:     in.SpecBody,
		Affects:      strings.Join(in.Affects, "\n"),
		ChangedFiles: strings.Join(in.ChangedFiles, "\n"),
		Diff:         changes,
	})
	run := agentRun{
		role: "drift", activity: store.SandboxActivitySpecCheck, at: r.pieceOf(in.Task), prompt: prompt, folders: []string{in.Folder},
		book: func(out *agentOutput) { r.recordUsage(in.Task, store.SandboxActivitySpecCheck, 0, out) },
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
