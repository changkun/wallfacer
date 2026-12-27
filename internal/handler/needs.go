// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"
	"latere.ai/x/pkg/watcher"

	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/envconfig"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/notice"
	"latere.ai/x/wallfacer/internal/rules"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// A need is why work goes no further before the person does something.
type need struct {
	about, why string
	path       string    // the page of the console on which they see it
	from       time.Time // since when the work stands like this
	// after is how long it has to last before they are told, where it may still
	// end by itself.
	after time.Duration

	since time.Time // since when it is known here
	told  bool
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
		b.needs = nil
		return
	}
	needs, first := b.needsNow(ctx, nil), b.needs == nil
	// What others have done is known only once the server has answered.
	ofTeam := b.newsOfTeam()
	maps.Copy(needs, ofTeam)
	firstOfTeam := !b.hearsTeam
	b.hearsTeam = ofTeam != nil
	var news []*need
	for id, n := range needs {
		n.since, n.told = now, first || firstOfTeam && ofTeam[id] != nil
		if before, ok := b.needs[id]; ok {
			n.since, n.told = before.since, before.told
		}
		if !n.told && now.Sub(n.since) >= n.after {
			n.told = true
			news = append(news, n)
		}
	}
	b.needs = needs
	if len(news) > 0 {
		b.crier(ctx, b.noticeOf(news))
	}
}

func (b *Board) noticeOf(news []*need) notice.Notice {
	if len(news) == 1 {
		return b.noticeAbout(news[0].about, news[0].why, news[0].path)
	}
	about := make([]string, 0, len(news))
	for _, n := range news {
		about = append(about, n.about)
	}
	slices.Sort(about)
	return b.noticeAbout(fmt.Sprintf("%d tasks need you", len(news)), strings.Join(about, ", "), "/board")
}

// noticeAbout names the workspace too, because the person can be in another one.
func (b *Board) noticeAbout(title, text, path string) notice.Notice {
	return notice.Notice{Title: title, Text: text + " · " + b.record().Label(), Path: path, Workspace: b.id}
}

// needsNow returns what needs the person at present, by the task, the folder, or what
// was said. It is about the tasks that they may see.
func (b *Board) needsNow(ctx context.Context, who *store.Principal) map[string]*need {
	needs := map[string]*need{}
	var lands time.Time // since when the first task of the line is accepted
	for _, t := range b.store.TasksForPrincipal(ctx, who, true) {
		// Others see landed work also when it is archived, and can write about it.
		if r := t.UnreadRemark(); r != nil {
			needs[r.ID.String()] = &need{
				about: t.Label(), why: r.Name + ": " + sanitize.Truncate(strings.Join(strings.Fields(r.Text), " "), longestSaid),
				from: r.Sent, path: pathOfTask(&t) + "&tab=overview",
			}
		}
		if t.Status == store.TaskStatusCommitting && t.Landing != nil && (lands.IsZero() || t.Landing.AcceptedAt.Before(lands)) {
			lands = t.Landing.AcceptedAt
		}
		if why, after := b.whyItNeedsPerson(ctx, &t); why != "" {
			needs[t.ID.String()] = &need{about: t.Label(), why: why, from: t.UpdatedAt, after: after, path: pathOfTask(&t)}
		}
	}
	maps.Copy(needs, b.asksOfTeam())
	if lands.IsZero() {
		return needs
	}
	for _, folder := range b.Folders() {
		if q := b.runner.Question(ctx, folder); q != nil {
			needs[q.Folder] = needOfLine(q)
			needs[q.Folder].from = lands
		}
	}
	return needs
}

// needOfLine is that accepted work cannot land in a repository.
func needOfLine(q *runner.Question) *need {
	n := &need{about: "Nothing lands in " + filepath.Base(q.Folder), path: "/board"}
	n.why = fmt.Sprintf("%s has gone on here and on the remote", q.Branch)
	if q.NoAnswer != "" {
		n.why, n.after = "The remote does not answer", endsByItself
	}
	return n
}

// whyItNeedsPerson returns why a task goes no further without its person, or nothing
// while it does, or while the automation or another task has it go on.
func (b *Board) whyItNeedsPerson(ctx context.Context, t *store.Task) (why string, after time.Duration) {
	if t.IsRoutine() || t.HasNews() || t.HasLeft() {
		return "", 0
	}
	if who := b.whoChanged(t); who != "" {
		return who + " has changed the text, so it does not start by itself", 0
	}
	if t.Status == store.TaskStatusFailed {
		if retries, _ := b.retries(t); retries {
			return "", 0
		}
		return "The task failed", 0
	}
	if t.Status != store.TaskStatusWaiting || t.WaitsForHost() || t.WaitsForAnswer() || b.may(rules.Start) && t.IsAsked(b.record().TurnsAlone()) || b.isJudged(t) {
		return "", 0
	}
	switch ready, _ := b.readyToSubmit(t); {
	case t.FailureCategory == store.FailureCategorySilent:
		return "The agent did not respond and was ended", 0
	case ready && b.lacksReview(t, true):
		return "The work is not reviewed yet", 0
	case ready && !b.needsNoLook(ctx, t):
		return "The work has changes that a person looks at before they land", 0
	case ready && b.AutosubmitEnabled():
		return "The work is ready, but was not accepted by itself", endsByItself
	case t.Landing != nil && t.Landing.Stop != nil:
		return t.Landing.Stop.Text, 0
	case t.ReviewOutcome == store.ReviewAttacks:
		return "The review found faults", 0
	case t.ReviewOutcome == store.ReviewUnfinished:
		return "The review came to no result", 0
	case t.LastTestResult == "fail":
		return "The test did not pass", 0
	}
	return "The task waits for you", 0
}

// isJudged reports whether the work of a waiting task is being tested or reviewed by
// itself, or will be as soon as there is room.
func (b *Board) isJudged(t *store.Task) bool {
	if b.reviewSupersedesTest(t) {
		return b.isReviewRunning(t.ID) || t.ReviewOutcome == "" && !t.IsOnHost() && !t.IsCutOff() && !b.breakers["auto-review"].isOpen()
	}
	return b.isReviewRunning(t.ID) || b.AutotestEnabled() && b.needsTest(t) && !b.breakers["auto-test"].isOpen()
}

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
	b.crier(ctx, b.noticeAbout(about, "Since “"+broken.note.Subject+"”", "/shipping"))
}

// hasJustLanded reports whether the checks of the work of a task may still run on
// its branch.
func hasJustLanded(t *store.Task) bool {
	return slices.ContainsFunc(t.Landings(), func(m store.Merge) bool { return time.Since(m.At) < checksTake })
}
