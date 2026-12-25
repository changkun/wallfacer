// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"log/slog"
	"maps"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
)

// A CommitMessageGenerator writes the message of a commit. It is
// runner.GenerateCommitMessage outside of tests.
type CommitMessageGenerator func(ctx context.Context, data prompts.CommitData) (string, error)

// planCommitScopeInstruction is the hint we splice into the commit-agent
// prompt so the generated subject carries the `(plan)` scope marker
// natively, without post-hoc string surgery. Also re-emphasizes the
// "no prose, no code fences" contract because some agents wrap the real
// commit message in explanatory text otherwise — sanitizeAgentCommitMessage
// is the second line of defense.
const planCommitScopeInstruction = "This is a planning round commit touching only specs/. " +
	"In the subject line's path prefix, append the scope `(plan)` before the colon, " +
	"e.g. `specs/local/auth(plan): add OAuth breakdown`. " +
	"Keep the body under 400 characters. " +
	"Output the commit message and nothing else — no preamble, no explanation, " +
	"no markdown code fences, no surrounding prose.\n\n"

// planSubjectScopeRe matches a scope-prefixed subject `<path>: <rest>` so we
// can splice `(plan)` into it as a safety net when the agent ignored the
// scope instruction. Captures group 1 = path, group 2 = rest.
var planSubjectScopeRe = regexp.MustCompile(`^(\S+?):\s+(.*)$`)

// validCommitSubjectRe validates that a line actually looks like a
// scope-prefixed commit subject (`path: imperative`) rather than prose that happens to
// contain a colon. The path must start with an alphanumeric and may contain
// slashes, dots, dashes, and an optional `(scope)` suffix; whitespace is
// forbidden inside the path so a sentence like "Based on: the foo" cannot
// pass. Content after the colon must be non-empty and non-whitespace.
var validCommitSubjectRe = regexp.MustCompile(`^[A-Za-z0-9][\w./-]*(\([\w-]+\))?:\s+\S`)

// fencedBlockRe extracts the contents of the first ``` fenced block in a
// string. Group 1 is the body between the fences; the opening fence line
// may carry a language tag. Non-greedy so nested text is not swallowed.
var fencedBlockRe = regexp.MustCompile("(?s)```[^\n]*\n(.*?)\n```")

const (
	// planRoundTrailerPrefix anchors planning commits in `git log --grep`.
	// Lives in the commit body as a git-style trailer so the subject line can
	// follow the scope-prefixed `<path>: <imperative subject>` convention.
	planRoundTrailerPrefix = "Plan-Round: "

	// planThreadTrailerPrefix identifies the chat thread that produced a
	// planning commit. Undo queries this trailer to find the most recent
	// commit written by the caller's thread regardless of commit ordering
	// across threads.
	planThreadTrailerPrefix = "Plan-Thread: "

	// planCommitScope tags planning commits inside the subject-line scope
	// (e.g. `specs/local/auth(plan): ...`). Matches conventional-commits
	// scope style.
	planCommitScope = "(plan)"

	// Caps keep subjects one-line and bodies short enough to stay readable
	// in `git log --oneline` and PR review tooling. Applied in runes, not
	// bytes, so multi-byte characters do not blow the budget.
	roundSubjectMax = 60
	roundBodyMax    = 400
	roundBodyWrap   = 72
)

// A SpecsSnapshot is the state of a workspace's uncommitted specs when a round
// began. What differs from it afterwards was written by the round.
type SpecsSnapshot struct {
	Workspace string
	files     gitcommit.Snapshot
}

// SnapshotSpecs leaves out a workspace git cannot read: without its state, the
// round could not be told from the user's own edits.
func SnapshotSpecs(ctx context.Context, workspaces []string) []SpecsSnapshot {
	var out []SpecsSnapshot
	for _, ws := range workspaces {
		files, err := gitcommit.Take(ctx, ws, "specs")
		if err != nil {
			slog.Warn("the round's specs will not be committed", "workspace", ws, "err", err)
			continue
		}
		out = append(out, SpecsSnapshot{Workspace: ws, files: files})
	}
	return out
}

// A Round is a message of the user and the reply to it.
type Round struct {
	Message string
	Reply   string
	Thread  string
}

// CommitRound commits the specs that were written since the snapshot, with a
// scope-prefixed message of the form:
//
//	<primary-path>(plan): <imperative subject>
//
//	<body explaining what and why>
//
//	Plan-Round: N
//
// Specs that depend on the written ones are marked stale in the same commit, so
// that undoing the round also undoes that.
//
// generate writes the subject and body, so that the voice matches the rest of
// the git log. Without it, or when it fails or returns nothing usable, both are
// derived from the reply and the primary path.
//
// It returns the number of the round, or 0 when there was nothing to commit.
func (s SpecsSnapshot) CommitRound(ctx context.Context, round Round, generate CommitMessageGenerator) (int, error) {
	files, err := s.files.Written(ctx, s.Workspace)
	if err != nil || len(files) == 0 {
		return 0, err
	}
	primary := primaryPlanPath(files)
	files = append(files, fanOutPlanningStaleness(ctx, s.Workspace, files)...)
	n := nextPlanRound(ctx, s.Workspace)
	generated := ""
	if generate != nil {
		generated = s.generateMessage(ctx, round, files, generate)
	}
	message := buildPlanCommitMessage(generated, round.Reply, primary, n, round.Thread)
	committed, err := gitcommit.Files(ctx, s.Workspace, message, files)
	if err != nil || len(committed) == 0 {
		return 0, err
	}
	return n, nil
}

// generateMessage has the agent write the message of the commit. It is empty
// when the agent fails.
func (s SpecsSnapshot) generateMessage(ctx context.Context, round Round, files []string, generate CommitMessageGenerator) string {
	recentLog, err := cmdexec.Git(s.Workspace, "log", "-n", "10", "--format=%s").WithContext(ctx).Output()
	if err != nil {
		recentLog = "" // a repository without commits
	}
	message, err := generate(ctx, prompts.CommitData{
		Prompt:    planCommitScopeInstruction + strings.TrimSpace(round.Message),
		DiffStat:  planDiffStat(ctx, s.Workspace, files),
		RecentLog: recentLog,
	})
	if err != nil {
		slog.Warn("planning commit agent failed; using deterministic fallback", "workspace", s.Workspace, "err", err)
		return ""
	}
	return strings.TrimSpace(message)
}

// planDiffStat summarizes the changes to files for the commit-message agent.
// It is empty in a repository without commits.
func planDiffStat(ctx context.Context, ws string, files []string) string {
	stat, _ := cmdexec.Git(ws, append([]string{"--literal-pathspecs", "diff", "--stat", "HEAD", "--"}, files...)...).
		WithContext(ctx).Output()
	created, _ := cmdexec.Git(ws, append([]string{"--literal-pathspecs", "ls-files", "--others", "--"}, files...)...).
		WithContext(ctx).Output()
	if created == "" {
		return stat
	}
	return strings.TrimSpace(stat + "\nNew files:\n" + created)
}

// planFanOutBroadThreshold logs a notice when a single planning round marks
// more than this many specs stale — a signal that an edited spec's coupling
// (depends_on or affects) may be too broad.
const planFanOutBroadThreshold = 20

// fanOutPlanningStaleness marks the live dependents of the specs in files as
// stale and returns the ones it wrote. A spec whose only change is its updated
// timestamp does not fan out. A failure is logged and the round is committed
// without the cascade.
func fanOutPlanningStaleness(ctx context.Context, ws string, files []string) []string {
	modified := planModifiedSpecs(files)
	if len(modified) == 0 {
		return nil
	}
	tree, err := spec.BuildTree(filepath.Join(ws, "specs"))
	if err != nil {
		slog.Warn("plan fan-out: build spec tree failed", "ws", ws, "err", err)
		return nil
	}

	impacted := make(map[string]bool)
	for _, src := range modified {
		if planEditUpdatedOnly(ctx, ws, src) {
			continue
		}
		for _, p := range slices.Concat(spec.DependsOnImpact(tree, src), spec.AffectsImpactFromSpec(tree, src)) {
			// Authors edited the modified specs themselves.
			if !slices.Contains(modified, p) {
				impacted[p] = true
			}
		}
	}
	if len(impacted) == 0 {
		return nil
	}

	resolve := func(rel string) string { return filepath.Join(ws, filepath.FromSlash(rel)) }
	applied, err := spec.FanOutStale(tree, slices.Sorted(maps.Keys(impacted)), resolve, time.Now())
	if err != nil {
		slog.Warn("plan fan-out: some stale writes failed", "ws", ws, "err", err)
	}
	if len(applied) > planFanOutBroadThreshold {
		slog.Warn("plan fan-out: broad cascade", "ws", ws, "count", len(applied))
	}
	return applied
}

// planModifiedSpecs returns the spec documents among files, leaving out
// README.md and files that are not markdown.
func planModifiedSpecs(files []string) []string {
	var out []string
	for _, p := range files {
		if strings.HasSuffix(p, ".md") && path.Base(p) != "README.md" {
			out = append(out, p)
		}
	}
	return out
}

// planEditUpdatedOnly reports whether the staged change to relPath touches only
// the `updated` frontmatter field (no body or other frontmatter change). Such a
// bump should not fan out. A new file (absent at HEAD) or any parse failure is
// treated as a real change so fan-out runs.
func planEditUpdatedOnly(ctx context.Context, ws, relPath string) bool {
	pre, err := cmdexec.Git(ws, "show", "HEAD:./"+relPath).WithContext(ctx).Output()
	if err != nil {
		return false
	}
	preSpec, err := spec.ParseBytes([]byte(pre), relPath)
	if err != nil {
		return false
	}
	postSpec, err := spec.ParseFile(filepath.Join(ws, filepath.FromSlash(relPath)))
	if err != nil {
		return false
	}
	return specSemanticEqual(preSpec, postSpec)
}

// specSemanticEqual compares two specs on everything except the updated
// timestamp and derived fields (path, track). Body counts as semantic.
func specSemanticEqual(a, b *spec.Spec) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Title != b.Title || a.Status != b.Status || a.Effort != b.Effort || a.Author != b.Author {
		return false
	}
	if !a.Created.Equal(b.Created.Time) {
		return false
	}
	if !slices.Equal(a.DependsOn, b.DependsOn) || !slices.Equal(a.Affects, b.Affects) {
		return false
	}
	if (a.DispatchedTaskID == nil) != (b.DispatchedTaskID == nil) {
		return false
	}
	if a.DispatchedTaskID != nil && *a.DispatchedTaskID != *b.DispatchedTaskID {
		return false
	}
	// Compare bodies trimmed: the pre-image comes from `git show`, whose output
	// is trailing-newline-trimmed, while the post-image is read from disk.
	// Trailing whitespace is not a semantic change.
	return strings.TrimSpace(a.Body) == strings.TrimSpace(b.Body)
}
