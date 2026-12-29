// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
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
// The error is ErrNothingToUndo, or wraps gitcommit.ErrConflict, after which
// nothing has changed, or gitcommit.ErrEditsStashed, after which the round is
// undone and the user's own edits are in the git stash. The workspace is set
// with either.
func UndoRound(ctx context.Context, places []spec.Place, thread string) (UndoneRound, error) {
	var newest roundCommit
	var place spec.Place
	for _, p := range places {
		// Each place counts its rounds from 1, so only the time tells which of
		// two is newer.
		if commit, found := findRound(ctx, p, thread); found && commit.time > newest.time {
			newest, place = commit, p
		}
	}
	if newest.hash == "" {
		return UndoneRound{}, ErrNothingToUndo
	}
	undone := UndoneRound{Round: newest.round, Summary: newest.summary(), Workspace: place.Folder}
	diff, err := cmdexec.Git(place.Versioned(), gitpatch.Args("show", newest.hash, "--", place.InGit(spec.Usual)+"/")...).WithContext(ctx).Output()
	if err != nil {
		return undone, fmt.Errorf("read round %d: %w", newest.round, err)
	}
	undone.Tasks = extractDispatchedTaskIDs(diff)
	message := buildRevertSubject(undone.Summary, undone.Round) +
		"\n\n" + planRoundTrailerPrefix + strconv.Itoa(nextPlanRound(ctx, place)) +
		"\n" + planThreadTrailerPrefix + thread
	undone.Files, err = place.Revert(ctx, newest.hash, message)
	return undone, err
}

// roundCommit is a commit with the trailer of a round.
type roundCommit struct {
	hash, subject string
	round         int
	time          int64 // of the commit, in seconds
}

// summary returns the subject without its path, or the empty string when the
// subject has another form.
func (c roundCommit) summary() string {
	if m := planCommitSubject.FindStringSubmatch(strings.TrimSpace(c.subject)); m != nil {
		return strings.TrimSpace(m[2])
	}
	return ""
}

// findRound returns the newest round of the thread in the place that no later commit
// reverted. A revert has the number of a round of its own, so the subject tells
// the two apart.
func findRound(ctx context.Context, place spec.Place, thread string) (roundCommit, bool) {
	var newest roundCommit
	reverted := map[int]bool{}
	for _, c := range roundCommits(ctx, place, thread) { // newest first
		if round, isRevert := revertedRoundFromSubject(c.subject); isRevert {
			reverted[round] = true
		} else if !reverted[c.round] && c.round > newest.round {
			newest = c
		}
	}
	return newest, newest.hash != ""
}

// roundCommits returns the rounds and reverts of the thread in the place, newest first.
// An empty thread stands for all of them.
func roundCommits(ctx context.Context, place spec.Place, thread string) []roundCommit {
	// %x00 separates fields; %x1E terminates records.
	out, err := cmdexec.Git(place.Versioned(), "log",
		"--grep=^"+planRoundTrailerPrefix,
		"--format=%H%x00%ct%x00%s%x00%B%x1E").WithContext(ctx).Output()
	if err != nil {
		return nil // no repository, or one without commits
	}
	var commits []roundCommit
	for record := range strings.SplitSeq(out, "\x1E") {
		fields := strings.SplitN(strings.TrimLeft(record, "\n"), "\x00", 4)
		if len(fields) < 4 {
			continue
		}
		subject, body := fields[2], fields[3]
		if by := planThreadTrailer.FindStringSubmatch(body); thread != "" && (by == nil || by[1] != thread) {
			continue
		}
		number := planRoundTrailer.FindStringSubmatch(body)
		if number == nil {
			continue
		}
		round, err := strconv.Atoi(number[1])
		if err != nil {
			continue // more digits than a round can have
		}
		when, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue // git always writes a number
		}
		commits = append(commits, roundCommit{hash: fields[0], subject: subject, round: round, time: when})
	}
	return commits
}

// nextPlanRound returns the next round number to use for a planning
// commit in the place. Counts the number of `Plan-Round:` trailers reachable
// from HEAD and adds one.
func nextPlanRound(ctx context.Context, place spec.Place) int {
	out, err := cmdexec.Git(place.Versioned(), "log", "--format=%H",
		"--grep=^"+planRoundTrailerPrefix).WithContext(ctx).Output()
	if err != nil || out == "" {
		return 1
	}
	return len(strings.Split(strings.TrimSpace(out), "\n")) + 1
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
