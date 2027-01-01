// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/spec"
)

// planCommitSubject parses a scope-prefixed planning commit subject like
// "specs/local/auth(plan): add OAuth breakdown" as written by
// [WrittenSpecs.Commit]. Group 1 is the primary-path scope, group 2 is the
// imperative summary. A missing summary yields an empty group rather than
// a match failure, so `<path>(plan):` alone still parses (git's default
// --cleanup=strip drops the trailing space).
var planCommitSubject = regexp.MustCompile(`^(\S+)\(plan\):\s*(.*)$`)

// planRoundTrailer parses the `Plan-Round: N` git trailer that
// [WrittenSpecs.Commit] writes at the bottom of the commit body. This is
// what `git log --grep="^Plan-Round: "` anchors on.
var planRoundTrailer = regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(planRoundTrailerPrefix) + `(\d+)\s*$`)

// planThreadTrailer parses the `Plan-Thread: <id>` git trailer that
// identifies the chat thread that wrote the commit.
var planThreadTrailer = regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(planThreadTrailerPrefix) + `(\S+)\s*$`)

// addedDispatchLine matches unified-diff added lines that set a UUID
// dispatched_task_id. Excludes diff headers like "+++ b/specs/..." since
// those don't begin with "+dispatched_task_id:".
var addedDispatchLine = regexp.MustCompile(
	`(?m)^\+dispatched_task_id:\s*([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})`)

// ErrNothingToUndo is returned for a chat without a round that still applies.
var ErrNothingToUndo = errors.New("the chat has no round to undo")

// An UndoneRound is what UndoRound took back.
type UndoneRound struct {
	Round     int
	Summary   string
	Files     []string
	Workspace string
	// Tasks are the tasks that the round had sent to the board.
	Tasks []uuid.UUID
}

// UndoRound reverts the newest round of the thread that still applies, in
// whichever of the places it is. The revert is a commit of its own with
// the trailers of the thread, so rounds of other threads stay in place and
// numbers keep rising.
//
// The error is ErrNothingToUndo, or wraps place.ErrChangedSince, after which
// nothing has changed, or place.ErrEditsStashed, after which the round is
// undone and the user's own edits are in the git stash. The workspace is set
// with either.
func UndoRound(ctx context.Context, places []spec.Place, thread string) (UndoneRound, error) {
	var newest roundCommit
	var in spec.Place
	for _, p := range places {
		// Each place counts its rounds from 1, so only the time tells which of
		// two is newer.
		commit, err := findRound(ctx, p, thread)
		if err != nil {
			return UndoneRound{}, fmt.Errorf("read the rounds in %s: %w", p.Folder, err) // the newest may be there
		}
		if commit.At.After(newest.At) {
			newest, in = commit, p
		}
	}
	if newest.Hash == "" {
		return UndoneRound{}, ErrNothingToUndo
	}
	undone := UndoneRound{Round: newest.round, Summary: newest.summary(), Workspace: in.Folder}
	diff, cut, err := in.PatchOf(ctx, newest.Logged)
	if err != nil {
		return undone, fmt.Errorf("read round %d: %w", newest.round, err)
	}
	if cut {
		slog.Warn("undo a round: its tasks are looked for in the first part of its changes", "workspace", in.Folder, "round", newest.round)
	}
	undone.Tasks = extractDispatchedTaskIDs(diff)
	message := buildRevertSubject(undone.Summary, undone.Round) +
		"\n\n" + planRoundTrailerPrefix + strconv.Itoa(nextPlanRound(ctx, in)) +
		"\n" + planThreadTrailerPrefix + thread
	undone.Files, err = in.Revert(ctx, newest.Hash, message)
	return undone, err
}

// roundCommit is a commit with the trailer of a round.
type roundCommit struct {
	place.Logged
	round int
}

// summary returns the subject without its path, or the empty string when the
// subject has another form.
func (c roundCommit) summary() string {
	if m := planCommitSubject.FindStringSubmatch(strings.TrimSpace(c.Subject)); m != nil {
		return strings.TrimSpace(m[2])
	}
	return ""
}

// findRound returns the newest round of the thread in the place that no later commit
// reverted, if there is one. A revert has the number of a round of its own, so the
// subject tells the two apart.
func findRound(ctx context.Context, in spec.Place, thread string) (roundCommit, error) {
	commits, err := roundCommits(ctx, in, thread)
	var newest roundCommit
	reverted := map[int]bool{}
	for _, c := range commits { // newest first
		if round, isRevert := revertedRoundFromSubject(c.Subject); isRevert {
			reverted[round] = true
		} else if !reverted[c.round] && c.round > newest.round {
			newest = c
		}
	}
	return newest, err
}

// roundCommits returns the rounds and reverts of the thread in the place, newest first.
// An empty thread stands for all of them.
func roundCommits(ctx context.Context, in spec.Place, thread string) ([]roundCommit, error) {
	logged, err := in.Log(ctx, place.Which{Line: planRoundTrailerPrefix})
	var commits []roundCommit
	for _, c := range logged {
		if by := planThreadTrailer.FindStringSubmatch(c.Message); thread != "" && (by == nil || by[1] != thread) {
			continue
		}
		number := planRoundTrailer.FindStringSubmatch(c.Message)
		if number == nil {
			continue
		}
		round, err := strconv.Atoi(number[1])
		if err != nil {
			continue // more digits than a round can have
		}
		commits = append(commits, roundCommit{Logged: c, round: round})
	}
	return commits, err
}

// nextPlanRound returns the next round number to use for a planning commit in the place: one more
// than there are commits with such a number.
func nextPlanRound(ctx context.Context, in spec.Place) int {
	commits, err := in.Log(ctx, place.Which{Line: planRoundTrailerPrefix})
	if err != nil {
		slog.Warn("the rounds of a chat are not known, and are counted from the first again", "workspace", in.Folder, "err", err)
	}
	return len(commits) + 1
}

// revertSubjectPrefix prefixes the subject line of a revert commit so
// findRound can tell reverts from forward rounds. The
// "(plan)" scope is retained so the commit still threads through
// planCommitSubject-aware tooling.
const revertSubjectPrefix = "planning(plan): revert round "

// buildRevertSubject builds a commit subject for a `git revert` of a
// planning round. The subject carries the original round number so
// findRound can mark the round as un-applied when
// scanning the log.
func buildRevertSubject(originalSummary string, originalRound int) string {
	s := revertSubjectPrefix + strconv.Itoa(originalRound)
	if originalSummary != "" {
		s += " (" + originalSummary + ")"
	}
	// Keep subject lines from growing absurdly long. Truncate by rune, not
	// byte, so a multi-byte (e.g. CJK) summary is not cut mid-rune into an
	// invalid-UTF-8 subject.
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return s
}

// revertedRoundFromSubject parses a revert commit's subject and returns
// the original round number it reverts, or (0, false) when the subject
// isn't a planning-revert.
func revertedRoundFromSubject(subject string) (int, bool) {
	subject = strings.TrimSpace(subject)
	rest, ok := strings.CutPrefix(subject, revertSubjectPrefix)
	if !ok {
		return 0, false
	}
	// Round number runs until end, space, or '('.
	end := len(rest)
	for i, r := range rest {
		if r == ' ' || r == '(' {
			end = i
			break
		}
	}
	n, err := strconv.Atoi(rest[:end])
	if err != nil {
		return 0, false
	}
	return n, true
}

// extractDispatchedTaskIDs scans a unified diff for lines that add a
// dispatched_task_id and returns the UUIDs, de-duplicated, in order of
// first appearance.
func extractDispatchedTaskIDs(diff string) []uuid.UUID {
	matches := addedDispatchLine.FindAllStringSubmatch(diff, -1)
	ids := make([]uuid.UUID, 0, len(matches))
	seen := make(map[string]bool, len(matches))
	for _, m := range matches {
		raw := m[1]
		if seen[raw] {
			continue
		}
		seen[raw] = true
		id, err := uuid.Parse(raw)
		if err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}
