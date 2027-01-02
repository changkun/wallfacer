// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package core

import (
	"context"
	"sync"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/bell"
	"latere.ai/x/wallfacer/internal/pkg/inflight"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/programlogin"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/speech"
	"latere.ai/x/wallfacer/internal/work"
	"latere.ai/x/wallfacer/internal/workspace"
)

// App is what all boards share: the workspaces, the runner, the settings and the connections
// of the person. It opens and closes the boards.
type App struct {
	Workspaces *workspace.Manager
	boards     *boards
	Runner     runner.Interface
	workServer *work.Server // changes the tasks of all boards
	configDir  string
	envFile    string
	reg        *metrics.Registry

	// background tracks the goroutines that nobody waits for; see GoBackground.
	background inflight.Group

	// teams are the organizations that this computer has joined. teamSaid tells that what one
	// of them says about specs is not as it was.
	teams    Teams
	teamSaid *bell.Bell

	signIns *programlogin.Desk
	checks  accountChecks
	offers  offers
	host    Host

	// github is the connection of the person to GitHub. Nil until SetGitHub.
	github *github.Connection
	// shipped keeps what GitHub said about the branches of repositories.
	shipped *shipping.States
	// atRest is what waits in the workspaces whose board is closed.
	atRest atRest
	// linear is the connection of the person to Linear. Nil until SetLinear.
	linear *linear.Connection
	// takingIssues is held while issues with a label come to the Inbox. Two workspaces can have
	// the same repository, and one event is enough.
	takingIssues sync.Mutex
	// speech is what writes down what is said. Nil until SetSpeech.
	speech *speech.Choice
	// hearing is held by the one note whose sound is being written down.
	hearing chan struct{}
	// releases are those that are being made.
	releases releases

	// place is where the code is, and the work of the tasks.
	place place.Place

	diffCache *diffCache
	sizeCache *sizeCache
	upstreams *upstreams

	// crier shows a message to the person, also when they do not look. Nil until
	// SetCrier.
	crier func(context.Context, notice.Notice)
	// rules are those of the organization. Nil until SetRules.
	rules *rules.Book
	// hookFiles has the answers of the person to the hooks that repositories bring.
	hookFiles *hookfile.Book
	// wishes is what they want to be told. It is read again after the settings
	// were changed.
	wishes *lazy[wishes]

	// cachedMaxParallel has the limit of parallel tasks from the env file, so that
	// maxConcurrentTasks does not read it on every call. Invalidate on env config update.
	cachedMaxParallel *lazy[int]

	commandRegistry *agentsession.CommandRegistry

	retentionDays int // how long a deleted task is kept
}

// EnvFile returns the path of the file that holds the settings, which is empty
// when there is none.
func (a *App) EnvFile() string { return a.envFile }

// CommandRegistry returns the commands that a chat knows.
func (a *App) CommandRegistry() *agentsession.CommandRegistry { return a.commandRegistry }

// SignIns returns the sign-ins to the programs that run models.
func (a *App) SignIns() *programlogin.Desk { return a.signIns }

// RunningAgents returns the agents that work now, for all workspaces. When the place cannot tell,
// there are none.
func (a *App) RunningAgents(ctx context.Context) []place.Running {
	running, err := a.place.Running(ctx)
	if err != nil {
		logger.Core.Warn("which agents work is not known", "error", err)
	}
	return running
}

// New returns the app with the workspaces that the manager has, whose code is in this place. It
// opens none of them.
func New(workspaces *workspace.Manager, r runner.Interface, configDir string, reg *metrics.Registry) *App {
	a := &App{
		commandRegistry: agentsession.NewCommandRegistry(),
		Workspaces:      workspaces,
		boards:          newBoards(),
		Runner:          r,
		place:           workspaces.Code,
		teams:           noTeams{},
		teamSaid:        new(bell.Bell),
		host:            noHost{},
		configDir:       configDir,
		retentionDays:   constants.DefaultTombstoneRetentionDays,
		envFile:         r.EnvFile(),
		diffCache:       newDiffCache(),
		sizeCache:       &sizeCache{},
		upstreams:       newUpstreams(workspaces.Code),
		shipped:         shipping.NewStates(workspaces.Code, nil),
		hearing:         make(chan struct{}, 1),
		signIns:         programlogin.NewDesk(),
		reg:             reg,
	}
	a.workServer = work.NewServer(r, a.openTasks)
	a.wishes = newLazy(func() wishes { return readWishes(a.envFile) })
	a.cachedMaxParallel = newLazy(func() int {
		cfg, err := envconfig.Parse(a.envFile)
		if err != nil || cfg.MaxParallelTasks <= 0 {
			return constants.DefaultMaxConcurrentTasks
		}
		return cfg.MaxParallelTasks
	})
	workspaces.OnDelete(a.closeBoard)
	return a
}
