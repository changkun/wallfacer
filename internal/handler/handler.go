// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"sync"
	"time"

	"latere.ai/x/pkg/metrics"
	"latere.ai/x/pkg/pubsub"
	"latere.ai/x/pkg/trackedwg"

	wadversarial "latere.ai/x/wallfacer/internal/adversarial"
	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/programlogin"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/work"
	"latere.ai/x/wallfacer/internal/workspace"
)

// Handler holds dependencies for all HTTP API handlers.
type Handler struct {
	workspace *workspace.Manager
	boards    *boards
	runner    runner.Interface
	work      *work.Server // changes the tasks of all boards
	configDir string
	envFile   string
	startTime time.Time
	reg       *metrics.Registry

	// background tracks the goroutines the handler starts and does not wait
	// for; see goBackground.
	background trackedwg.WaitGroup

	// teams are the organizations that this computer has joined. teamSaid tells that what one
	// of them says about specs is not as it was.
	teams    Teams
	teamSaid *pubsub.Hub[struct{}]
	// verifier drives adversarial post-run verification (review). It is set
	// once in NewHandler and never mutated; ReviewEnabled() is the runtime gate.
	verifier wadversarial.Verifier

	signIns *programlogin.Desk
	checks  accountChecks

	// pageTickets are the addresses under which pages can be read.
	pageTickets pageTickets

	version string // of this server, for /api/config
	host    Host

	// github is the connection of the person to GitHub. Nil until SetGitHub.
	github *github.Connection
	// shipped keeps what GitHub said about the branches of repositories.
	shipped *shipping.States
	// linear is the connection of the person to Linear. Nil until SetLinear.
	linear *linear.Connection
	// takingIssues is held while tasks are made of issues with a label. Two workspaces can have
	// the same repository, and one task is enough.
	takingIssues sync.Mutex
	// speech is what writes down what is said. Nil until SetSpeech.
	speech *speech.Choice
	// hearing is held by the one note whose sound is being written down.
	hearing chan struct{}
	// releases are those that are being made.
	releases releases

	diffCache          *diffCache
	sizeCache          *sizeCache
	commitsBehindCache *commitsBehindCache
	upstreams          *upstreams

	// crier shows a message to the person, also when they do not look. Nil until
	// SetCrier.
	crier func(context.Context, notice.Notice)
	// team is the organization that sees some workspaces. It is empty until SetTeam.
	// rules are those of the organization. Nil until SetRules.
	rules *rules.Book
	// hookFiles has the answers of the person to the hooks that repositories bring.
	hookFiles *hookfile.Book
	// wishes is what they want to be told. It is read again after the settings
	// were changed.
	wishes *lazy[wishes]

	// cachedMaxParallel and cachedMaxTestParallel cache the configured parallel
	// task limits so that maxConcurrentTasks/maxTestConcurrentTasks do not
	// re-parse the env file on every call. Invalidate on env config update.
	cachedMaxParallel     *lazy[int]
	cachedMaxTestParallel *lazy[int]

	commandRegistry *agentsession.CommandRegistry

	retentionDays int // how long a deleted task is kept
}

// EnvFile returns the path of the file that holds the settings, which is empty
// when there is none.
func (h *Handler) EnvFile() string { return h.envFile }

// NewHandler returns the handler of the workspaces that the manager has. It opens
// none of them.
func NewHandler(workspaces *workspace.Manager, r runner.Interface, configDir string, reg *metrics.Registry) *Handler {
	h := &Handler{
		commandRegistry:    agentsession.NewCommandRegistry(),
		workspace:          workspaces,
		boards:             newBoards(),
		runner:             r,
		teams:              noTeams{},
		teamSaid:           pubsub.NewHub[struct{}](),
		host:               noHost{},
		configDir:          configDir,
		retentionDays:      constants.DefaultTombstoneRetentionDays,
		envFile:            r.EnvFile(),
		diffCache:          newDiffCache(),
		sizeCache:          &sizeCache{},
		commitsBehindCache: newCommitsBehindCache(constants.CommitsBehindCacheTTL),
		upstreams:          newUpstreams(),
		shipped:            shipping.NewStates(nil),
		hearing:            make(chan struct{}, 1),
		signIns:            programlogin.NewDesk(),
		startTime:          time.Now(),
		reg:                reg,
	}
	h.work = work.NewServer(r, h.openTasks)
	h.wishes = newLazy(func() wishes { return readWishes(h.envFile) })
	h.cachedMaxParallel = newLazy(func() int {
		cfg, err := envconfig.Parse(h.envFile)
		if err != nil || cfg.MaxParallelTasks <= 0 {
			return constants.DefaultMaxConcurrentTasks
		}
		return cfg.MaxParallelTasks
	})
	h.cachedMaxTestParallel = newLazy(func() int {
		cfg, err := envconfig.Parse(h.envFile)
		if err != nil || cfg.MaxTestParallelTasks <= 0 {
			return constants.DefaultMaxTestConcurrentTasks
		}
		return cfg.MaxTestParallelTasks
	})
	// Initialize the review verifier once; ReviewEnabled() is the runtime gate.
	h.verifier = wadversarial.NewReviewVerifier(r)
	workspaces.OnDelete(h.closeBoard)
	return h
}
