// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/cmdexec"
)

// A DriftTester judges how far what was built differs from its spec.
type DriftTester interface {
	AssessDrift(ctx context.Context, in DriftTestInput) (DriftVerdict, error)
}

// DriftTestInput is what a DriftTester judges: a spec and the changes of the
// task that built it.
type DriftTestInput struct {
	Task         uuid.UUID
	Folder       string // that the spec is about
	SpecBody     string
	Affects      []string
	Diff         string
	ChangedFiles []string
}

// Complete marks the spec complete without looking at what was built.
func (f File) Complete(ctx context.Context) error {
	defer changing.Lock(f.Folder)()
	return f.change(ctx, "mark "+string(StatusComplete), f.with(map[string]any{"status": string(StatusComplete)}))
}

// Assess puts a validated spec in testing, has the changes judged that a task made between
// the commits base and tip, and gives the spec the status that follows. When the
// drift is large, the specs that depend on it become stale in the same commit.
// A spec whose tester fails stays in testing and says why.
func (f File) Assess(ctx context.Context, tester DriftTester, task uuid.UUID, base, tip string) error {
	s, err := f.enterTesting(ctx, base, tip)
	if err != nil {
		return err
	}
	changed := strings.FieldsFunc(f.diff(ctx, base, tip, "--name-only", "-z"), func(r rune) bool { return r == 0 })
	verdict, err := tester.AssessDrift(ctx, DriftTestInput{
		Task:         task,
		Folder:       f.Folder,
		SpecBody:     s.Body,
		Affects:      s.Affects,
		Diff:         f.diff(ctx, base, tip),
		ChangedFiles: changed,
	})
	defer changing.Lock(f.Folder)()
	if err != nil {
		held := f.change(ctx, "tester failed, awaiting retry", f.with(map[string]any{
			"testing_pending": fmt.Sprintf("tester failed at %s: %v", time.Now().Format(time.RFC3339), err),
		}))
		return errors.Join(fmt.Errorf("assess drift: %w", err), held)
	}
	return f.applyVerdict(ctx, verdict, changed)
}

// enterTesting puts a validated spec in testing and returns the spec as it was.
func (f File) enterTesting(ctx context.Context, base, tip string) (*Spec, error) {
	defer changing.Lock(f.Folder)()
	s, err := f.Read()
	if err != nil {
		return nil, err
	}
	if s.Status != StatusValidated {
		return nil, &StatusError{f.Path, s.Status, StatusTesting}
	}
	fields := map[string]any{"status": string(StatusTesting)}
	if base != "" && tip != "" {
		fields["implementation_commit"] = base + ".." + tip
	}
	return s, f.change(ctx, "enter testing", f.with(fields))
}

// applyVerdict ends the test of the spec with a verdict. The caller holds [changing].
func (f File) applyVerdict(ctx context.Context, verdict DriftVerdict, changed []string) error {
	level := ClassifyDrift(verdict)
	status, spreads := DriftOutcome(level)
	c := Change{place: f.Place, turns: []turn{f.tested(status, formatOutcome(level, verdict))}}
	if err := c.write(); err != nil {
		return err
	}
	if spreads {
		c = c.And(spreadStale(f.Place, func(tree *Tree) []string {
			return slices.Concat(DependsOnImpact(tree, f.Path), AffectsImpactFromDiff(tree, changed, f.Path))
		}))
	}
	subject := fmt.Sprintf("%s: mark %s", f.Path, status)
	if status == StatusStale {
		subject += fmt.Sprintf(" (drift: %s)", level)
	}
	c.commit(ctx, subject)
	return nil
}

// diff compares two commits of the folder's repository. It is empty when there is
// nothing to compare.
func (f File) diff(ctx context.Context, base, tip string, flags ...string) string {
	if base == "" || tip == "" {
		return ""
	}
	out, err := cmdexec.Git(f.Folder, slices.Concat([]string{"diff"}, flags, []string{base + ".." + tip})...).
		WithContext(ctx).Output()
	if err != nil {
		slog.Warn("spec: read the changes of the task", "path", f.Path, "err", err)
		return ""
	}
	return out
}

// formatOutcome renders the drift verdict as the spec body's Outcome section.
func formatOutcome(level DriftLevel, v DriftVerdict) string {
	var b strings.Builder
	fmt.Fprintf(&b, "**Drift: %s** (%s)\n\n", level, time.Now().Format(time.DateOnly))
	if len(v.Unexpected) > 0 {
		fmt.Fprintf(&b, "- Unexpected files: %s\n", strings.Join(v.Unexpected, ", "))
	}
	if len(v.Missing) > 0 {
		fmt.Fprintf(&b, "- Missing files: %s\n", strings.Join(v.Missing, ", "))
	}
	if v.Criteria.Total > 0 {
		fmt.Fprintf(&b, "- Criteria: %d/%d satisfied, %d diverged\n",
			v.Criteria.Satisfied, v.Criteria.Total, v.Criteria.Diverged)
	}
	if s := strings.TrimSpace(v.Summary); s != "" {
		fmt.Fprintf(&b, "\n%s\n", s)
	}
	return b.String()
}
