// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bufio"
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/reply"
)

// maxReviewRoundBytes caps a single round body in the transcript response so one
// pathological round can't bloat the payload.
const maxReviewRoundBytes = 256 * 1024

// maxReviewTranscriptLineBytes caps one record of transcript.jsonl. A record is
// a timestamp, a fork and round number, a role and a relative path, so the cap
// is far above anything review writes; a longer line is a damaged transcript.
const maxReviewTranscriptLineBytes = 8 * 1024 * 1024

// reviewRound is one proposer-or-critic turn in a fork's debate.
//
//ts:export ReviewRound
type reviewRound struct {
	Round int    `json:"round"`
	Role  string `json:"role"` // "critic" | "proposer"
	Body  string `json:"body"` // round markdown
	TS    string `json:"ts"`
}

// reviewFork is one critic fork's ordered rounds.
//
//ts:export ReviewFork
type reviewFork struct {
	Index  int           `json:"index"`
	Rounds []reviewRound `json:"rounds"`
}

// reviewRunConfig describes how this task's review run is configured (what the
// trigger actually does): critic fork count, per-fork round cap, token budget,
// and which accounts take part.
//
//ts:export ReviewRunConfig
type reviewRunConfig struct {
	Forks     int      `json:"forks"`
	MaxRounds int      `json:"max_rounds"`
	CostCap   int      `json:"cost_cap"`
	Author    string   `json:"author"`
	Critics   []string `json:"critics"` // in turns
}

// reviewOutcome is the terminal result of a finished run, from end.json.
//
//ts:export ReviewTally
type reviewOutcome struct {
	Termination  string         `json:"termination"`   // steady-state, max-turn, cost-cap, malformed-output or interrupted
	TotalAttacks int            `json:"total_attacks"` // distinct attacks raised
	ByStatus     map[string]int `json:"by_status"`     // open/conceded/rebutted/...
	WallSeconds  int            `json:"wall_seconds"`
	Tokens       int            `json:"tokens"`
}

// reviewTranscriptResp is the GET …/tasks/{id}/review/transcript body.
// SessionID is empty when the task had no review. Truncated is set when the
// transcript could not be read to its end: Forks then holds the rounds read
// before the failure and later rounds are missing.
//
//ts:export ReviewTranscript
type reviewTranscriptResp struct {
	SessionID string           `json:"session_id"`
	Running   bool             `json:"running"`
	Config    *reviewRunConfig `json:"config,omitzero"`
	Outcome   *reviewOutcome   `json:"outcome,omitzero"`
	Forks     []reviewFork     `json:"forks"`
	Truncated bool             `json:"truncated,omitzero"`
}

// reviewTranscriptLine mirrors the subset of review's state.TranscriptRecord we read
// from <session>/transcript.jsonl.
type reviewTranscriptLine struct {
	TS    string `json:"ts"`
	Fork  int    `json:"fork"`
	Round int    `json:"round"`
	Role  string `json:"role"`
	Path  string `json:"path"`
}

// ReviewTranscript returns the live trajectory of the most recent review
// verification run for a task: each critic fork's proposer/critic rounds with
// their markdown bodies, read from review's incrementally-written session dir.
// A task without a review has an empty session ID and no forks.
func (b *Board) ReviewTranscript(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	s := b.store
	task, err := s.GetTask(r.Context(), id)
	if err != nil {
		fail(w, r, failTaskNotFound, nil)
		return
	}

	resp := reviewTranscriptResp{
		// Authoritative: the live in-flight set, not an on-disk signal.
		Running: b.isReviewRunning(id),
		Forks:   []reviewFork{},
	}
	sessionDir, sessionID, found := newestReviewSession(reviewStateDir(primaryWorktree(task.WorktreePaths)))
	if !found {
		reply.JSON(w, http.StatusOK, resp)
		return
	}

	// A transcript that stops being readable part way still has rounds worth
	// showing, so the read error marks the response instead of failing it.
	transcript, err := readReviewTranscript(sessionDir)
	if err != nil {
		logger.Handler.WarnContext(r.Context(), "review transcript: read stopped before the end",
			"task", id, "session_dir", sessionDir, "error", err)
	}

	forks, rounds, costCap := b.reviewTuning()
	author := b.authorOf(task).Harness
	var critics []string
	for i, on := range wadversarial.Critics(b.runner.Computer(task.Folders(b.Folders())...), author) {
		if i < forks {
			critics = append(critics, harness.Choice{Harness: on}.Named())
		}
	}
	resp.SessionID = sessionID
	resp.Config = &reviewRunConfig{
		Forks:     forks,
		MaxRounds: rounds,
		CostCap:   costCap,
		Author:    harness.Choice{Harness: author}.Named(),
		Critics:   critics,
	}
	resp.Forks = transcript
	resp.Outcome = readReviewOutcome(sessionDir)
	resp.Truncated = err != nil
	reply.JSON(w, http.StatusOK, resp)
}

// readReviewOutcome reads the terminal stats from <sessionDir>/end.json. Returns
// nil while the run is still in flight (no end.json yet).
func readReviewOutcome(sessionDir string) *reviewOutcome {
	b, err := os.ReadFile(filepath.Join(sessionDir, "end.json"))
	if err != nil {
		return nil
	}
	var ef struct {
		Termination struct {
			Reason string `json:"reason"`
		} `json:"termination"`
		Stats struct {
			TotalAttacks int            `json:"total_attacks"`
			ByStatus     map[string]int `json:"by_status"`
			TokensUsed   int            `json:"tokens_used"`
			WallSeconds  int            `json:"wall_seconds"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(b, &ef, jsonopt.Read); err != nil {
		return nil
	}
	return &reviewOutcome{
		Termination:  ef.Termination.Reason,
		TotalAttacks: ef.Stats.TotalAttacks,
		ByStatus:     ef.Stats.ByStatus,
		WallSeconds:  ef.Stats.WallSeconds,
		Tokens:       ef.Stats.TokensUsed,
	}
}

// newestReviewSession returns the most-recently-modified session dir under
// <stateDir>/sessions/ (the current or last run). found is false when no
// session exists.
func newestReviewSession(stateDir string) (dir, id string, found bool) {
	if stateDir == "" {
		return "", "", false
	}
	root := filepath.Join(stateDir, "sessions")
	entries, err := os.ReadDir(root)
	if err != nil {
		return "", "", false
	}
	var newestMod int64 = -1
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		if m := info.ModTime().UnixNano(); m > newestMod {
			newestMod = m
			id = e.Name()
			dir = filepath.Join(root, e.Name())
		}
	}
	return dir, id, dir != ""
}

// readReviewTranscript parses <sessionDir>/transcript.jsonl and reads each
// referenced round file, grouped by fork in append order. Returns nil, nil when
// the transcript does not exist yet (a run that just started). When the file
// cannot be opened, or the read stops before the end (an I/O error, or a line
// over maxReviewTranscriptLineBytes, which ends the scan), it returns the
// rounds read up to that point together with the error.
func readReviewTranscript(sessionDir string) ([]reviewFork, error) {
	path := filepath.Join(sessionDir, "transcript.jsonl")
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return []reviewFork{}, nil
	}
	if err != nil {
		return []reviewFork{}, fmt.Errorf("open review transcript: %w", err)
	}
	defer func() { _ = f.Close() }()

	byFork := map[int]*reviewFork{}
	var order []int
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), maxReviewTranscriptLineBytes)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		var rec reviewTranscriptLine
		if err := json.Unmarshal(line, &rec, jsonopt.Read); err != nil {
			continue
		}
		body := readRoundBody(sessionDir, rec.Path)
		fk := byFork[rec.Fork]
		if fk == nil {
			fk = &reviewFork{Index: rec.Fork}
			byFork[rec.Fork] = fk
			order = append(order, rec.Fork)
		}
		fk.Rounds = append(fk.Rounds, reviewRound{
			Round: rec.Round, Role: rec.Role, Body: body, TS: rec.TS,
		})
	}

	forks := make([]reviewFork, 0, len(order))
	for _, idx := range order {
		forks = append(forks, *byFork[idx])
	}
	if err := sc.Err(); err != nil {
		return forks, fmt.Errorf("read review transcript %s: %w", path, err)
	}
	return forks, nil
}

// readRoundBody reads a round markdown file referenced by a transcript record.
// rel must be a relative path inside the session dir; absolute paths or any
// ".." escape are rejected so a crafted transcript cannot read outside it.
func readRoundBody(sessionDir, rel string) string {
	if rel == "" || filepath.IsAbs(rel) {
		return ""
	}
	clean := filepath.Clean(rel)
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return ""
	}
	b, err := os.ReadFile(filepath.Join(sessionDir, clean))
	if err != nil {
		return ""
	}
	if len(b) > maxReviewRoundBytes {
		return strings.ToValidUTF8(string(b[:maxReviewRoundBytes]), "") + "\n… (truncated)"
	}
	return string(b)
}
