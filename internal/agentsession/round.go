// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitcommit"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// A CommitMessageGenerator writes the message of a commit in the workspace of a snapshot.
type CommitMessageGenerator func(ctx context.Context, data prompts.CommitData) (string, error)

// planCommitScopeInstruction goes before the message of the person in the prompt for a commit
// message, so that the first line has the scope `(plan)`. What the agent answers beside the
// message is taken away by sanitizeAgentCommitMessage.
const planCommitScopeInstruction = "This commit changes specs only. " +
	"Write `(plan)` before the colon of the first line, as in `<path>(plan): add OAuth breakdown`, " +
	"and keep the text below it under 400 characters.\n\n"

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
	by        workcopy.Person // before an agent could set another one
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
		out = append(out, SpecsSnapshot{Workspace: ws, files: files, by: workcopy.PersonOf(ctx, ws)})
	}
	return out
}

// Written returns the specs that the round has written, as far as they are there now.
func (s SpecsSnapshot) Written(ctx context.Context) (WrittenSpecs, error) {
	files, err := s.files.Written(ctx, s.Workspace)
	return WrittenSpecs{Workspace: s.Workspace, files: files, by: s.by}, err
}

// WrittenSpecs are the files of a workspace that a round has written.
type WrittenSpecs struct {
	Workspace string
	files     []string
	by        workcopy.Person
}

// A Round is a message of the user and the reply to it.
type Round struct {
	Message string
	Reply   string
	Thread  string
	// Change is what the server has done to the specs of the workspace because of the round,
	// after it was asked what the round has written.
	Change spec.Change
}

// Commit commits the written specs and the change of the round, with a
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
func (w WrittenSpecs) Commit(ctx context.Context, round Round, generate CommitMessageGenerator) (int, error) {
	if len(w.files) == 0 {
		return 0, nil
	}
	stale := spreadStale(ctx, w.Workspace, w.files)
	n := nextPlanRound(ctx, w.Workspace)
	generated := ""
	if generate != nil {
		generated = w.generateMessage(ctx, round, slices.Concat(w.files, stale.Specs()), generate)
	}
	message := buildPlanCommitMessage(generated, round.Reply, primaryPlanPath(w.files), n, round.Thread)
	committed, err := gitcommit.FilesAndEdit(ctx, w.Workspace, w.by, message, w.files, round.Change.And(stale).Edit())
	if err != nil || len(committed) == 0 {
		return 0, err
	}
	return n, nil
}

// generateMessage has the agent write the message of the commit. It is empty
// when the agent fails.
func (w WrittenSpecs) generateMessage(ctx context.Context, round Round, files []string, generate CommitMessageGenerator) string {
	recentLog, err := cmdexec.Git(w.Workspace, "log", "-n", "10", "--format=%s").WithContext(ctx).Output()
	if err != nil {
		recentLog = "" // a repository without commits
	}
	message, err := generate(ctx, prompts.CommitData{
		Prompt:    planCommitScopeInstruction + strings.TrimSpace(round.Message),
		DiffStat:  planDiffStat(ctx, w.Workspace, files),
		RecentLog: recentLog,
	})
	if err != nil {
		slog.Warn("planning commit agent failed; using deterministic fallback", "workspace", w.Workspace, "err", err)
		return ""
	}
	return strings.TrimSpace(message)
}

// planDiffStat summarizes the changes to files for the commit-message agent.
// It is empty in a repository without commits.
func planDiffStat(ctx context.Context, ws string, files []string) string {
	const readable = "core.quotePath=false" // git writes other letters than those of ASCII as numbers
	stat, _ := cmdexec.Git(ws, append([]string{"-c", readable, "--literal-pathspecs", "diff", "--stat", "HEAD", "--"}, files...)...).
		WithContext(ctx).Output()
	created, _ := cmdexec.Git(ws, append([]string{"-c", readable, "--literal-pathspecs", "ls-files", "--others", "--"}, files...)...).
		WithContext(ctx).Output()
	if created == "" {
		return stat
	}
	return strings.TrimSpace(stat + "\nNew files:\n" + created)
}

// spreadStale marks the dependents of the specs in files as stale. A spec that asks for the
// same as before has no impact, and neither has a round that deletes archived specs: what it
// changes in others is what pointed at them.
func spreadStale(ctx context.Context, ws string, files []string) (stale spec.Change) {
	if slices.ContainsFunc(files, func(file string) bool { return deletedFromArchive(ws, file) }) {
		return stale
	}
	modified := planModifiedSpecs(files)
	sources := slices.DeleteFunc(slices.Clone(modified), func(path string) bool { return staysTheSame(ctx, ws, path) })
	if len(sources) == 0 {
		return stale
	}
	return spec.SpreadStale(ws, func(tree *spec.Tree) []string {
		var impacted []string
		for _, source := range sources {
			impacted = slices.Concat(impacted, spec.DependsOnImpact(tree, source), spec.AffectsImpactFromSpec(tree, source))
		}
		// The round itself says what the status of its own specs is.
		return slices.DeleteFunc(impacted, func(path string) bool { return slices.Contains(modified, path) })
	})
}

// deletedFromArchive reports whether the round deleted this file, and it was that of an
// archived spec. One that was brought back is at its old path again.
func deletedFromArchive(ws, file string) bool {
	live := spec.LogicalPath(file)
	return live != file && !exists(ws, file) && !exists(ws, live)
}

func exists(ws, file string) bool {
	_, err := os.Lstat(filepath.Join(ws, filepath.FromSlash(file)))
	return err == nil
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

// staysTheSame reports whether the round leaves what the spec at relPath asks for: only its
// date is new, or it is complete now, which is what its dependents wait for. A new file
// (absent at HEAD) and one that cannot be read are changes.
func staysTheSame(ctx context.Context, ws, relPath string) bool {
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
	finished := preSpec.Status != spec.StatusComplete && postSpec.Status == spec.StatusComplete
	return finished || specSemanticEqual(preSpec, postSpec)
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
