// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package shipping

import (
	"context"
	"slices"

	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/release"
	"latere.ai/x/wallfacer/internal/shipping/shipchoice"
	"latere.ai/x/wallfacer/internal/store"
)

// A Way is how far the work of a task has come in one repository. Each of its
// stages is known from git or from the host, so what somebody does in a terminal
// counts as well.
//
//ts:export ShippingWay
type Way struct {
	Folder     string `json:"folder"`
	Repository string `json:"repository"` // its name
	Branch     string `json:"branch"`
	// Commit is the one as which the work is on the branch, or empty.
	Commit string  `json:"commit"`
	Stages []Stage `json:"stages"`
	// Place and Step are where it is in the line, as in Coming.
	Place int               `json:"place"`
	Step  store.LandingStep `json:"step,omitempty"`
	// Pull is the open pull request, or null.
	Pull    *Pull       `json:"pull"`
	Problem HostProblem `json:"problem,omitempty"`
}

// A Stage is one part of a Way.
//
//ts:export ShippingStage
type Stage struct {
	Name  StageName  `json:"name"`
	State StageState `json:"state"`
	// Of is the version of a release, or the environment of a deployment.
	Of string `json:"of,omitempty"`
}

// StageName says what a stage is about.
//
//ts:export ShippingStageName
type StageName string

// The stages in their order. Those between the pull request and the branch are
// only there before it is merged.
const (
	StagePull       StageName = "pull"
	StagePullChecks StageName = "pull_checks"
	StageReview     StageName = "review"
	StageQueue      StageName = "queue"
	StageBranch     StageName = "branch"
	StageChecks     StageName = "checks"
	StageReleased   StageName = "released"
	StageDeployed   StageName = "deployed"
)

// StageState is how far a stage is.
//
//ts:export ShippingStageState
type StageState string

// The states of a stage. One that waits is next, and nothing works on it.
const (
	StageAhead  StageState = "ahead"
	StageWaits  StageState = "waits"
	StageRuns   StageState = "runs"
	StageFailed StageState = "failed"
	StageDone   StageState = "done"
)

// stageUnknown is the state of a stage that the repository does not have, or that
// nothing is known about. It is left out.
const stageUnknown = ""

// Way returns how far the work has come. It is false for work that nobody has
// accepted yet and that has no pull request.
func (s Source) Way(ctx context.Context, code place.Place, w Work, chosen shipchoice.Shipping) (Way, bool) {
	pull, open := s.openPullOf(w)
	if w.Tip == "" && w.Place == 0 && w.PullID == "" && !open {
		return Way{}, false
	}
	way := Way{Folder: s.Folder, Repository: s.Name, Branch: s.Branch, Commit: w.Tip, Place: w.Place, Step: w.Step}
	if s.OnHost {
		way.Problem = problemOf(s.Known.Err)
	}
	if open {
		way.Pull = s.pullOf(w, pull)
	}
	landed := w.Tip != "" && (chosen.Land == shipchoice.LandHere || code.Repository(s.Folder).IsIn(ctx, w.Tip, s.Sent))
	byPull := chosen.Land.ByPull() || w.PullID != "" || open
	if byPull {
		way.Stages = append(way.Stages, Stage{Name: StagePull, State: s.pullStage(w, open, landed)})
	}
	if byPull && !landed {
		way.Stages = append(way.Stages, inReview(way.Pull, chosen.Land == shipchoice.LandPullAuto && s.Known.State.Rules.Queue)...)
	}
	way.Stages = append(way.Stages,
		Stage{Name: StageBranch, State: branchStage(w, byPull, landed)},
		Stage{Name: StageChecks, State: s.checksSince(w.Tip, landed)},
	)
	way.Stages = append(way.Stages, s.toUsers(ctx, code, chosen.Release, w.Tip, landed)...)
	way.Stages = slices.DeleteFunc(way.Stages, func(stage Stage) bool { return stage.State == stageUnknown })
	return way, true
}

// inReview has the stages of a pull request until it is merged.
func inReview(p *Pull, queue bool) []Stage {
	stages := []Stage{{Name: StagePullChecks, State: checksOfPull(p)}, {Name: StageReview, State: reviewOf(p)}}
	if queue || p != nil && p.Queue != nil {
		stages = append(stages, Stage{Name: StageQueue, State: queueOf(p)})
	}
	return stages
}

// toUsers has the stages after a commit is on the branch.
func (s Source) toUsers(ctx context.Context, code place.Place, when shipchoice.Release, commit string, landed bool) []Stage {
	switch when {
	case shipchoice.ReleaseTag:
		tag, state := s.releasedIn(ctx, code, commit, landed)
		return []Stage{{Name: StageReleased, State: state, Of: tag}}
	case shipchoice.ReleaseLanding:
		var stages []Stage
		repo := code.Repository(s.Folder)
		for _, environment := range s.environments(ctx, repo) {
			stages = append(stages, Stage{Name: StageDeployed, State: s.deployedTo(ctx, repo, environment, commit, landed), Of: environment})
		}
		return stages
	}
	return nil
}

// pullStage says whether there is a pull request. One that was closed without a
// merge has failed.
func (s Source) pullStage(w Work, open, landed bool) StageState {
	switch {
	case open, landed:
		return StageDone
	case w.PullID == "":
		return StageAhead
	}
	i := slices.IndexFunc(s.Known.State.Pulls, func(p github.Pull) bool { return p.ID == w.PullID })
	if i >= 0 && s.Known.State.Pulls[i].State == github.PullClosed {
		return StageFailed
	}
	return StageDone
}

func checksOfPull(p *Pull) StageState {
	if p == nil {
		return StageAhead
	}
	switch p.Checks.State {
	case github.CheckPassed:
		return StageDone
	case github.CheckFailed:
		return StageFailed
	case github.CheckRunning:
		return StageRuns
	}
	return stageUnknown
}

func reviewOf(p *Pull) StageState {
	if p == nil {
		return stageUnknown // whether one is needed is known with the pull request
	}
	switch p.Review {
	case github.ReviewApproved:
		return StageDone
	case github.ReviewChanges:
		return StageFailed
	case github.ReviewNeeded:
		return StageWaits
	}
	if p.Reviews > 0 || p.Comments > 0 {
		return StageWaits // for whoever reads them
	}
	return stageUnknown
}

func queueOf(p *Pull) StageState {
	switch {
	case p == nil || p.Queue == nil:
		return StageAhead
	case p.Queue.Fails:
		return StageFailed
	}
	return StageRuns
}

// branchStage says whether the work is on the branch, where others get it.
func branchStage(w Work, byPull, landed bool) StageState {
	switch {
	case landed:
		return StageDone
	case w.Place == 1:
		return StageRuns
	case byPull:
		return StageAhead
	}
	return StageWaits
}

// checksSince says whether the branch passes with the work on it. The run of a
// commit is often ended by the next push, so a later commit that passed counts,
// and with it a failure that was repaired.
func (s Source) checksSince(commit string, landed bool) StageState {
	commits := s.Known.State.Commits
	if !slices.ContainsFunc(commits, func(c github.Commit) bool { return c.Checks.State != "" }) {
		return stageUnknown // the repository has none
	}
	if !landed {
		return StageAhead
	}
	at := slices.IndexFunc(commits, func(c github.Commit) bool { return c.Hash == commit })
	if at < 0 {
		return stageUnknown // too long ago
	}
	having := func(state github.CheckState) bool {
		return slices.ContainsFunc(commits[:at+1], func(c github.Commit) bool { return c.Checks.State == state })
	}
	switch {
	case having(github.CheckPassed):
		return StageDone
	case having(github.CheckRunning):
		return StageRuns
	case having(github.CheckFailed):
		return StageFailed
	}
	return StageWaits
}

func (s Source) releasedIn(ctx context.Context, code place.Place, commit string, landed bool) (tag string, state StageState) {
	if !landed {
		return "", StageAhead
	}
	// Without an answer of git it is shown as not released, which a look at the
	// page of the releases corrects.
	first, _ := release.First(ctx, code, s.Folder, commit)
	if tag = first[commit]; tag == "" {
		return "", StageWaits
	}
	return tag, StageDone
}

// environments names where commits of the branch are deployed to. Those of a
// preview get the commits of pull requests and are left out.
func (s Source) environments(ctx context.Context, repo place.Repository) []string {
	var names []string
	for _, d := range s.Known.State.Deployments {
		if !slices.Contains(names, d.Environment) && repo.IsIn(ctx, d.Commit, s.Sent) {
			names = append(names, d.Environment)
		}
	}
	return names
}

func (s Source) deployedTo(ctx context.Context, repo place.Repository, environment, commit string, landed bool) StageState {
	if !landed {
		return StageAhead
	}
	with := slices.DeleteFunc(slices.Clone(s.Known.State.Deployments), func(d github.Deployment) bool {
		return d.Environment != environment || !repo.IsIn(ctx, commit, d.Commit)
	})
	switch {
	case len(with) == 0:
		return StageWaits
	case slices.ContainsFunc(with, func(d github.Deployment) bool { return d.Active }):
		return StageDone
	case with[0].Failed:
		return StageFailed
	case with[0].Waits:
		return StageWaits
	}
	return StageRuns
}
