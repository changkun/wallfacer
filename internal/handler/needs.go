// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/pkg/watcher"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// A need is why work goes no further before the person does something.
type need struct {
	InboxItem
	stop
	project *string   // the ID of the one that it belongs to, or nil
	about   uuid.UUID // the task that it tells of, or uuid.Nil
	until   time.Time // when it is no news any more, or zero for what stays until it is done
	// by names who has said it, if that can be long after the board has opened, see [Board.heard].
	by string

	since time.Time // since when it is known here
	told  bool
}

// A stop is why work stands still, and what gets it going again.
type stop struct {
	why string
	do  string // is empty where why says it
	// after is how long it has to last before the person is told, where it may still
	// end by itself.
	after time.Duration
}

// said is the stop in a line that says what happened and what to do.
func (s stop) said() string {
	if s.do == "" {
		return s.why
	}
	return s.why + ". " + s.do
}

// longestSaid is how much of what somebody wrote the person is told.
const longestSaid = 160

// endsByItself is how long something that usually passes may last before the person
// hears of it.
const endsByItself = 10 * time.Minute

// checksTake is how long after a landing a branch is watched although nothing else is
// going on in its workspace.
const checksTake = 2 * time.Hour

// wishes is what the person wants to be told while they do not look.
type wishes struct {
	waiting, failing, production bool
	day                          envconfig.Morning
}

func readWishes(envFile string) wishes {
	cfg, err := envconfig.Parse(envFile)
	if err != nil {
		logger.Handler.Warn("nobody is told what work needs, because the settings cannot be read", "error", err)
	}
	return wishes{waiting: cfg.NotifyWaiting, failing: cfg.NotifyFailing, production: cfg.NotifyProduction, day: cfg.NotifyDay}
}

// SetCrier has the person told over say when work needs them. Without it nobody is,
// as on a server for several people, which has nobody to tell. It is called before
// [Handler.StartAutomation], like everything that a board needs from its start.
func (h *Handler) SetCrier(say func(context.Context, notice.Notice)) { h.crier = say }

// startNeedsWatcher tells the person when work of the board begins to need them.
func (b *Board) startNeedsWatcher(ctx context.Context) {
	if b.crier == nil {
		return
	}
	b.startWatcher(ctx, "needs", watcher.Config{
		Wake: b.store, Interval: constants.NeedsInterval, SettleDelay: constants.WatcherSettleDelay,
		Init: b.lookForNeeds, Action: b.lookForNeeds,
	})
}

func (b *Board) lookForNeeds(ctx context.Context) { b.tellNeeds(ctx, time.Now()) }

// startListening has a board know what there is at the moment in which the person
// wants to be told, so that what comes next is news.
func (b *Board) startListening(waiting, failing bool) {
	if b.crier == nil {
		return
	}
	if waiting {
		b.startPasses(b.lookForNeeds)
	}
	if failing {
		b.startPasses(b.lookAtHost)
	}
}

// tellNeeds tells the person of each need once, and again when it has ended and come
// back. Those that come together are one notice. What was there before the board
// opened, or before they wanted to be told, is no news.
func (b *Board) tellNeeds(ctx context.Context, now time.Time) {
	b.needsMu.Lock()
	defer b.needsMu.Unlock()
	if !b.wishes.Get().waiting {
		b.needs, b.heardOf = nil, nil
		return
	}
	heard := b.heard() // before the needs: whoever answers in between was not there yet
	needs, err := b.waiting(ctx, nil)
	if err != nil {
		logger.Handler.WarnContext(ctx, "the person is not told of all that waits", "workspace", b.id, "error", err)
		for id, n := range b.needs {
			if needs[id] == nil {
				needs[id] = n // it did not end, as far as is known
			}
		}
	}
	maps.Copy(needs, b.newsOfTeam())
	var news []*need
	for id, n := range needs {
		if n.Kind == InboxBranch || n.Kind == InboxError {
			delete(needs, id) // the settings have a switch of its own for each, see tellOfFailure and lookAtProduction
			continue
		}
		n.since, n.told = now, !b.heardOf[n.by]
		if before, ok := b.needs[id]; ok {
			n.since, n.told = before.since, before.told
		}
		if !n.told && now.Sub(n.since) >= n.after {
			n.told = true
			news = append(news, n)
		}
	}
	b.needs, b.heardOf = needs, heard
	if len(news) > 0 {
		b.crier(ctx, b.noticeOf(news))
	}
}

func (b *Board) noticeOf(news []*need) notice.Notice {
	var tasks []uuid.UUID
	titles := make([]string, 0, len(news))
	for _, n := range news {
		titles = append(titles, n.Title)
		if n.about != uuid.Nil {
			tasks = append(tasks, n.about)
		}
	}
	slices.Sort(titles)
	about := b.noticeAbout(fmt.Sprintf("%d things wait for you", len(news)), strings.Join(titles, ", "), "/inbox")
	if len(news) == 1 {
		about = b.noticeAbout(news[0].Title, news[0].said(), news[0].Path)
	}
	about.Tasks = tasks
	return about
}

// SeesNotice reports whether the one who asks may read a notice. Whoever is not signed in uses this
// computer, and nothing is hidden from them.
func (h *Handler) SeesNotice(r *http.Request, n notice.Notice) bool {
	who := principalFromRequest(r)
	if who == nil || n.Workspace == "" {
		return true
	}
	if _, ok := h.visibleWorkspace(r, n.Workspace); !ok {
		return false
	}
	if len(n.Tasks) == 0 {
		return true
	}
	ctx, sees := r.Context(), false
	if err := h.AtWorkspace(n.Workspace, func(b *Board) error {
		sees = b.showsAll(ctx, who, n.Tasks)
		return nil
	}); err != nil {
		logger.Handler.WarnContext(ctx, "a notice is not shown, because nobody knows whose tasks it tells of", "workspace", n.Workspace, "error", err)
	}
	return sees
}

// showsAll reports whether each of these tasks is still there, and who sees it.
func (b *Board) showsAll(ctx context.Context, who *store.Principal, tasks []uuid.UUID) bool {
	return !slices.ContainsFunc(tasks, func(id uuid.UUID) bool {
		t, err := b.store.GetTask(ctx, id)
		return err != nil || !who.Sees(t)
	})
}

// noticeAbout names the workspace too, because the person can be in another one.
func (b *Board) noticeAbout(title, text, path string) notice.Notice {
	return notice.Notice{Title: title, Text: text + " · " + b.record().Label(), Path: path, Workspace: b.id}
}

// heldParts returns a task once for each of its parts that waits for an answer to the hooks of a
// repository, as if it waited itself: the person knows the task and not its parts.
func (b *Board) heldParts(ctx context.Context, lead store.Task) (held []store.Task) {
	if lead.Parts.Going == 0 {
		return nil
	}
	for _, part := range b.store.PartsOf(ctx, lead.ID) {
		if part.HeldHooks != nil {
			lead.HeldHooks, lead.UpdatedAt = part.HeldHooks, part.UpdatedAt
			held = append(held, lead)
		}
	}
	return held
}

// needOfLine is that accepted work cannot land in a repository.
func needOfLine(q *runner.Question, since time.Time) *need {
	n := &need{Kind: InboxPaused, Title: "Merging is paused in " + filepath.Base(q.Folder), At: since, Path: "/board"}
	n.stop = stop{why: fmt.Sprintf("Local and remote %s have diverged", q.Branch), do: "Rebase your commits"}
	if q.NoAnswer != "" {
		n.stop = stop{why: "The remote is unreachable", do: "Check the network and your access", after: endsByItself}
	}
	return n
}

// whyItNeedsPerson returns why a task goes no further without its person, or nothing
// while it does, or while the automation or another task has it go on.
func (b *Board) whyItNeedsPerson(ctx context.Context, t *store.Task) stop {
	if t.IsRoutine() || t.HasNews() || t.HasLeft() {
		return stop{}
	}
	if who := b.whoChanged(t); who != "" {
		return stop{why: who + " edited the task. It does not start automatically", do: "Read the changes"}
	}
	if t.Status == store.TaskStatusFailed {
		if retries, _ := b.retries(t); retries {
			return stop{}
		}
		return stop{why: "The task failed", do: "See why, then retry it"}
	}
	if t.IsPaused(b.record().TurnsAlone()) {
		return stop{why: fmt.Sprintf("The task had %d turns without you", t.Alone), do: "Send it a message to continue"}
	}
	if t.Status != store.TaskStatusWaiting || t.WaitsForHost() || t.WaitsForAnswer() {
		return stop{}
	}
	if b.may(rules.Start) && (t.IsAsked(b.record().TurnsAlone()) || t.WaitsForParts()) {
		return stop{}
	}
	if t.HeldHooks != nil {
		return stop{why: "The hooks of " + filepath.Base(t.HeldHooks.Folder) + " are not allowed yet"}
	}
	hook, held := t.NotPassed()
	switch ready := b.readyToSubmit(t); {
	case t.FailureCategory == store.FailureCategorySilent:
		return stop{why: "The agent did not respond and was stopped", do: "Send it a message to continue"}
	case t.IsStopped():
		return stop{why: "You stopped the agent", do: "Send it a message to continue"}
	case t.Parts.Open() == 1:
		return stop{why: "A part of the task is not finished", do: "Send it a message to continue"}
	case t.Parts.Open() > 1:
		return stop{why: fmt.Sprintf("%d parts of the task are not finished", t.Parts.Open()), do: "Send it a message to continue"}
	case held && hook.Outcome == hooks.Failed:
		return stop{why: "“" + hook.Name + "” failed", do: "Have the agent fix it, or accept the work"}
	case held:
		return stop{why: "“" + hook.Name + "” could not run", do: "Run it again, or review the work yourself"}
	case ready && t.Evidence.Nothing:
		return stop{why: "The changes were not checked", do: "Have the agent check them, or merge the work"}
	case ready && t.Evidence.NotChecked > 0:
		return stop{why: "Some requirements were not checked", do: "Have the agent check them, or merge the work"}
	case ready && !b.needsNoLook(ctx, t):
		return stop{why: "Some of its files need your review"}
	case ready && b.AutosubmitEnabled():
		return stop{why: "The work is ready, but was not merged automatically", do: "Review and merge it", after: endsByItself}
	case t.Landing != nil && t.Landing.Stop != nil:
		return stop{why: strings.ReplaceAll(t.Landing.Stop.Text, "`", "")} // a notice has no Markdown
	}
	return answered
}

// answered is the usual stop: the agent is done with its turn, and nothing is wrong.
var answered = stop{why: "Waiting for you", do: "Read the agent's answer"}

// followsFailures reports whether the person wants to know when a branch fails.
func (b *Board) followsFailures() bool { return b.crier != nil && b.wishes.Get().failing }

// tellOfFailure tells the person once that a branch began to fail. How it was when
// it was looked at first is no news. While no checks have ended, as when GitHub does
// not answer, nothing is known of it.
func (b *Board) tellOfFailure(ctx context.Context, folder string, broken brokenBranch, fails bool) {
	news := ""
	switch {
	case fails:
		news = shipping.NewsOfFailure(broken.failure)
	case shipping.Releasable(broken.source.Known.State.Commits) == "":
		return
	}
	before, known := b.failures[folder]
	b.failures[folder] = news
	if !known || news == "" || news == before {
		return
	}
	about := fmt.Sprintf("%s fails in %s", broken.source.Branch, broken.source.Name)
	b.crier(ctx, b.noticeAbout(about, "Since “"+broken.note.Subject+"”", pathOfShipping))
}

// hasJustLanded reports whether the checks of the work of a task may still run on
// its branch.
func hasJustLanded(t *store.Task) bool {
	return slices.ContainsFunc(t.Landings(), func(m store.Merge) bool { return time.Since(m.At) < checksTake })
}
