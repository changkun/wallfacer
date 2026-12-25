// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package github

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// A CheckState is how a check stands, in the words of the console.
//
//ts:export CheckState
type CheckState string

// The states of a check, and of all checks of a commit together.
const (
	CheckPassed  CheckState = "passed"
	CheckFailed  CheckState = "failed"
	CheckRunning CheckState = "running" // also: waits for its turn or for a person
	// CheckNoResult is a check that somebody or something ended before it knew.
	// A newer push often ends the checks of the commit before it.
	CheckNoResult CheckState = "no_result"
)

// checkStates has the words of GitHub for the conclusion of a run, for a run
// that has none yet, and for a status that another service reports. A check that
// was skipped has no state here, because it says nothing about the commit.
var checkStates = map[string]CheckState{
	"SUCCESS": CheckPassed, "NEUTRAL": CheckPassed,
	"FAILURE": CheckFailed, "ERROR": CheckFailed, "TIMED_OUT": CheckFailed, "STARTUP_FAILURE": CheckFailed,
	"IN_PROGRESS": CheckRunning, "PENDING": CheckRunning, "QUEUED": CheckRunning, "WAITING": CheckRunning,
	"REQUESTED": CheckRunning, "EXPECTED": CheckRunning, "ACTION_REQUIRED": CheckRunning,
	"SKIPPED": "",
}

func checkState(word string) CheckState {
	if s, ok := checkStates[word]; ok {
		return s
	}
	return CheckNoResult // CANCELLED, STALE, and words that are new
}

// Checks counts the checks of a commit. Those that were skipped are not in it.
//
//ts:export CheckCounts
type Checks struct {
	State    CheckState `json:"state,omitempty"` // empty for a commit without checks
	Passed   int        `json:"passed"`
	Failed   int        `json:"failed"`
	Running  int        `json:"running"`
	NoResult int        `json:"no_result"`
}

func (c *Checks) add(s CheckState, n int) {
	switch s {
	case CheckPassed:
		c.Passed += n
	case CheckFailed:
		c.Failed += n
	case CheckRunning:
		c.Running += n
	case CheckNoResult:
		c.NoResult += n
	}
	switch {
	case c.Failed > 0:
		c.State = CheckFailed
	case c.Running > 0:
		c.State = CheckRunning
	case c.NoResult > 0:
		c.State = CheckNoResult
	case c.Passed > 0:
		c.State = CheckPassed
	}
}

// rollup is the part of a commit that counts its checks.
const rollupFields = `statusCheckRollup { contexts(first: 1) {
	checkRunCountsByState { state count }
	statusContextCountsByState { state count }
} }`

type rollup struct {
	Contexts struct {
		Runs     []stateCount `json:"checkRunCountsByState"`
		Statuses []stateCount `json:"statusContextCountsByState"`
	} `json:"contexts"`
}

type stateCount struct {
	State string `json:"state"`
	Count int    `json:"count"`
}

// checks accepts nil, which GitHub gives for a commit without checks.
func (r *rollup) checks() Checks {
	var c Checks
	if r != nil {
		for _, n := range append(r.Contexts.Runs, r.Contexts.Statuses...) {
			c.add(checkState(n.State), n.Count)
		}
	}
	return c
}

// A Check is one check of a commit.
//
//ts:export Check
type Check struct {
	// ID is the job in Actions, or 0 for a check of another service. Only a job
	// has a log here and can run again.
	ID        int64      `json:"id"`
	Name      string     `json:"name"`
	State     CheckState `json:"state"`
	Required  bool       `json:"required"`
	Text      string     `json:"text"` // what the check says about its result
	URL       string     `json:"url"`
	StartedAt time.Time  `json:"started_at,omitzero"`
	EndedAt   time.Time  `json:"ended_at,omitzero"`
}

const checksQuery = `query($owner: String!, $name: String!, $commit: GitObjectID!, $pull: Int!, $ofPull: Boolean!) {
	repository(owner: $owner, name: $name) { object(oid: $commit) { ... on Commit {
		statusCheckRollup { contexts(first: 100) { nodes {
			__typename
			... on CheckRun {
				databaseId name status conclusion title detailsUrl startedAt completedAt
				isRequired(pullRequestNumber: $pull) @include(if: $ofPull)
				checkSuite { workflowRun { databaseId } }
			}
			... on StatusContext {
				context state description targetUrl createdAt
				isRequired(pullRequestNumber: $pull) @include(if: $ofPull)
			}
		} } }
	} } }
}`

// Checks lists the checks of a commit, those that failed first and those that
// were skipped not at all. pull is the pull request that the commit belongs to,
// or 0; only a pull request says which checks are required.
func (c *Connection) Checks(ctx context.Context, repo Repo, commit string, pull int) ([]Check, error) {
	var answer struct {
		Repository struct {
			Object struct {
				Rollup *struct {
					Contexts struct {
						Nodes []checkNode `json:"nodes"`
					} `json:"contexts"`
				} `json:"statusCheckRollup"`
			} `json:"object"`
		} `json:"repository"`
	}
	vars := map[string]any{"owner": repo.Owner, "name": repo.Name, "commit": commit, "pull": pull, "ofPull": pull > 0}
	if err := c.graph(ctx, checksQuery, vars, &answer); err != nil {
		return nil, fmt.Errorf("read the checks of %s: %w", commit, err)
	}
	if answer.Repository.Object.Rollup == nil {
		return nil, nil
	}
	byState := map[CheckState][]Check{}
	for _, n := range answer.Repository.Object.Rollup.Contexts.Nodes {
		check := n.check()
		byState[check.State] = append(byState[check.State], check)
	}
	var all []Check
	for _, s := range []CheckState{CheckFailed, CheckRunning, CheckNoResult, CheckPassed} {
		all = append(all, byState[s]...)
	}
	return all, nil
}

// checkNode is a run of a check, or a status of another service. They have
// different fields.
type checkNode struct {
	Type       string `json:"__typename"`
	IsRequired bool   `json:"isRequired"`

	DatabaseID  int64     `json:"databaseId"`
	Name        string    `json:"name"`
	Status      string    `json:"status"`
	Conclusion  string    `json:"conclusion"`
	Title       string    `json:"title"`
	DetailsURL  string    `json:"detailsUrl"`
	StartedAt   time.Time `json:"startedAt"`
	CompletedAt time.Time `json:"completedAt"`
	CheckSuite  struct {
		WorkflowRun *struct{} `json:"workflowRun"`
	} `json:"checkSuite"`

	Context     string    `json:"context"`
	State       string    `json:"state"`
	Description string    `json:"description"`
	TargetURL   string    `json:"targetUrl"`
	CreatedAt   time.Time `json:"createdAt"`
}

func (n checkNode) check() Check {
	if n.Type == "StatusContext" {
		return Check{Name: n.Context, State: checkState(n.State), Required: n.IsRequired, Text: n.Description, URL: n.TargetURL, StartedAt: n.CreatedAt}
	}
	c := Check{Name: n.Name, Required: n.IsRequired, Text: n.Title, URL: n.DetailsURL, StartedAt: n.StartedAt, EndedAt: n.CompletedAt}
	if c.State = CheckRunning; n.Status == "COMPLETED" {
		c.State = checkState(n.Conclusion)
	}
	if n.CheckSuite.WorkflowRun != nil {
		c.ID = n.DatabaseID
	}
	return c
}

// LogLimit is how much of a log is given, in bytes.
const LogLimit = 16 << 10

// Log returns the end of the log of a job in Actions, up to the last error. What
// follows it is only the tidying up.
func (c *Connection) Log(ctx context.Context, repo Repo, job int64) (string, error) {
	var log []byte
	if err := c.rest(ctx, http.MethodGet, repo.path("/actions/jobs/%d/logs", job), nil, &log); err != nil {
		return "", fmt.Errorf("read the log of the job %d: %w", job, err)
	}
	return endOfLog(string(log)), nil
}

// Each line of a log begins with its time.
var logTime = regexp.MustCompile(`(?m)^\x{FEFF}?\d{4}-\d\d-\d\dT[\d:.]+Z ?`)

// A color, or another command to a terminal.
var logColor = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

func endOfLog(log string) string {
	log = logColor.ReplaceAllString(logTime.ReplaceAllString(strings.ReplaceAll(log, "\r\n", "\n"), ""), "")
	if at := strings.LastIndex(log, "##[error]"); at >= 0 {
		line, _, _ := strings.Cut(log[at:], "\n")
		log = log[:at] + line
	}
	var kept strings.Builder
	for line := range strings.Lines(log) {
		// The begin and the end of a part that the page of GitHub folds.
		if strings.HasPrefix(line, "##[endgroup]") {
			continue
		}
		line = strings.TrimPrefix(line, "##[group]")
		kept.WriteString(strings.TrimPrefix(line, "##[error]"))
	}
	return lastLines(strings.TrimSpace(kept.String()), LogLimit)
}

// lastLines returns the whole lines at the end of s that have at most n bytes
// together, or the end of the last line when that is longer.
func lastLines(s string, n int) string {
	if len(s) <= n {
		return s
	}
	end := s[len(s)-n:]
	if _, whole, ok := strings.Cut(end, "\n"); ok {
		return whole
	}
	return strings.ToValidUTF8(end, "")
}

// RunAgain runs a job in Actions once more, with the jobs that wait for it.
func (c *Connection) RunAgain(ctx context.Context, repo Repo, job int64) error {
	if err := c.rest(ctx, http.MethodPost, repo.path("/actions/jobs/%d/rerun", job), nil, nil); err != nil {
		return fmt.Errorf("run the job %d again: %w", job, err)
	}
	return nil
}
