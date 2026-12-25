// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"
)

// A DriftTester judges how far what was built differs from its spec.
type DriftTester interface {
	AssessDrift(ctx context.Context, in DriftTestInput) (DriftVerdict, error)
}

// DriftTestInput is what a DriftTester judges: a spec and the changes of the
// task that built it.
type DriftTestInput struct {
	SpecPath     string
	SpecBody     string
	Affects      []string
	Diff         string
	ChangedFiles []string
}

// Complete marks the spec complete without looking at what was built.
func (f File) Complete(ctx context.Context) error {
	return f.change(ctx, "mark "+string(StatusComplete), map[string]any{"status": string(StatusComplete)})
}

// Assess puts a validated spec in testing, has the changes between the commits
// base and tip judged, and gives the spec the status that follows. When the
// drift is large, the specs that depend on it become stale in the same commit.
// A spec whose tester fails stays in testing and says why.
func (f File) Assess(ctx context.Context, tester DriftTester, base, tip string) error {
	s, err := f.Read()
	if err != nil {
		return err
	}
	if s.Status != StatusValidated {
		return &StatusError{f.Path, s.Status, StatusTesting}
	}
	testing := map[string]any{"status": string(StatusTesting)}
	if base != "" && tip != "" {
		testing["implementation_commit"] = base + ".." + tip
	}
	if err := f.change(ctx, "enter testing", testing); err != nil {
		return err
	}

	changed := strings.FieldsFunc(f.diff(ctx, base, tip, "--name-only"), func(r rune) bool { return r == '\n' })
	verdict, err := tester.AssessDrift(ctx, DriftTestInput{
		SpecPath:     f.Path,
		SpecBody:     s.Body,
		Affects:      s.Affects,
		Diff:         f.diff(ctx, base, tip),
		ChangedFiles: changed,
	})
	if err != nil {
		held := f.change(ctx, "tester failed, awaiting retry", map[string]any{
			"testing_pending": fmt.Sprintf("tester failed at %s: %v", time.Now().Format(time.RFC3339), err),
		})
		return errors.Join(fmt.Errorf("assess drift: %w", err), held)
	}
	return f.applyVerdict(ctx, verdict, changed)
}

// applyVerdict ends the test of the spec with a verdict.
func (f File) applyVerdict(ctx context.Context, verdict DriftVerdict, changed []string) error {
	level := ClassifyDrift(verdict)
	status, spreads := DriftOutcome(level)
	if err := UpdateFrontmatter(f.Abs, map[string]any{
		"status":                string(status),
		"implementation_commit": nil,
		"testing_pending":       nil,
		"updated":               time.Now(),
	}); err != nil {
		return err
	}
	if err := SetOutcome(f.Abs, formatOutcome(level, verdict)); err != nil {
		slog.Warn("spec: write the outcome", "path", f.Path, "err", err)
	}
	written := []string{f.rel()}
	if spreads {
		written = append(written, f.markDependentsStale(changed)...)
	}
	subject := fmt.Sprintf("%s: mark %s", f.Path, status)
	if status == StatusStale {
		subject += fmt.Sprintf(" (drift: %s)", level)
	}
	Commit(ctx, f.Folder, subject, written...)
	return nil
}

// markDependentsStale marks what depends on the spec, or covers the changed
// files, as stale. It returns the paths that it wrote.
func (f File) markDependentsStale(changed []string) []string {
	tree, err := BuildTree(filepath.Join(f.Folder, "specs"))
	if err != nil {
		slog.Warn("spec: mark the dependents stale", "path", f.Path, "err", err)
		return nil
	}
	impacted := slices.Concat(DependsOnImpact(tree, f.Path), AffectsImpactFromDiff(tree, changed, f.Path))
	slices.Sort(impacted)
	resolve := func(path string) string { return filepath.Join(f.Folder, filepath.FromSlash(path)) }
	written, err := FanOutStale(tree, slices.Compact(impacted), resolve, time.Now())
	if err != nil {
		slog.Warn("spec: mark the dependents stale", "path", f.Path, "err", err)
	}
	return written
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
