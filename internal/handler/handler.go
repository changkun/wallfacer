// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"net/http"
	"sync"
	"time"

	"latere.ai/x/pkg/metrics"

	"latere.ai/x/wallfacer/internal/agentsession"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/github"
	"latere.ai/x/wallfacer/internal/hookfile"
	"latere.ai/x/wallfacer/internal/linear"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/bell"
	"latere.ai/x/wallfacer/internal/pkg/inflight"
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

	// background tracks the goroutines that nobody waits for; see goBackground.
	background inflight.Group

	// teams are the organizations that this computer has joined. teamSaid tells that what one
	// of them says about specs is not as it was.
	teams    Teams
	teamSaid *bell.Bell

	signIns *programlogin.Desk
	checks  accountChecks
	offers  offers

	// pageTickets are the addresses under which pages can be read.
	pageTickets *pageTickets

	version string // of this server, for /api/config
	host    Host
	// folderWindow reports whether the person who sends a request can choose a folder in a
	// window of the operating system.
	folderWindow func(*http.Request) bool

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
func (h *Handler) EnvFile() string { return h.envFile }

// CommandRegistry returns the commands that a chat knows.
func (h *Handler) CommandRegistry() *agentsession.CommandRegistry { return h.commandRegistry }

// SignIns returns the sign-ins to the programs that run models.
func (h *Handler) SignIns() *programlogin.Desk { return h.signIns }

// NewHandler returns the handler of the workspaces that the manager has. It opens
// none of them.
func NewHandler(workspaces *workspace.Manager, r runner.Interface, configDir string, reg *metrics.Registry) *Handler {
	h := &Handler{
		commandRegistry: agentsession.NewCommandRegistry(),
		workspace:       workspaces,
		boards:          newBoards(),
		runner:          r,
		teams:           noTeams{},
		teamSaid:        new(bell.Bell),
		host:            noHost{},
		folderWindow:    func(*http.Request) bool { return false },
		configDir:       configDir,
		retentionDays:   constants.DefaultTombstoneRetentionDays,
		envFile:         r.EnvFile(),
		diffCache:       newDiffCache(),
		sizeCache:       &sizeCache{},
		upstreams:       newUpstreams(),
		shipped:         shipping.NewStates(nil),
		hearing:         make(chan struct{}, 1),
		signIns:         programlogin.NewDesk(),
		pageTickets:     &pageTickets{},
		startTime:       time.Now(),
		reg:             reg,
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
	workspaces.OnDelete(h.closeBoard)
	return h
}
