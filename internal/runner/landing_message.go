// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitref"
	"latere.ai/x/wallfacer/internal/record"
	"latere.ai/x/wallfacer/internal/shipping"
	"latere.ai/x/wallfacer/internal/store"
)

// finishMessages writes into the commits of a share what no agent can know: the issue that
// the work resolves, and the record of who accepted it. A record that an agent wrote is
// taken out, also where none is kept, because it could be taken for one.
func (l *landing) finishMessages(ctx context.Context, task *store.Task, p *share) error {
	others := []string{p.base}
	if p.way.ByPull() {
		published, err := gitref.Tip(ctx, p.folder, gitbranch.Remote(p.branchThere()))
		if err != nil {
			return err
		}
		if published != "" {
			others = append(others, published)
		}
	}
	closes, kept := l.closes(ctx, task, p), l.keeps(ctx, task, p)
	messages, err := gitbranch.Messages(ctx, p.worktree, others)
	if err != nil {
		return err
	}
	finish(messages, closes, kept)
	return gitbranch.Reword(ctx, p.worktree, others, messages)
}

// finish writes the line closes and a record, which can both be missing, into the messages of commits.
// The last commit has all of the record.
func finish(messages []string, closes string, kept *record.Entry) {
	said := closes == ""
	for i, m := range messages {
		messages[i] = record.Without(m)
		said = said || slices.Contains(strings.Split(m, "\n"), closes) // by an agent that knows the way of the host
	}
	if last := len(messages) - 1; last >= 0 && !said {
		messages[last] += "\n\n" + closes
	}
	if kept == nil {
		return
	}
	for i := range messages {
		of := kept.OfTask()
		if i == len(messages)-1 {
			of = *kept
		}
		messages[i] += "\n\n" + of.String()
	}
}

// closes returns the line that names the issue which the work resolves, so that the host
// closes the issue when the commit is on the branch there. Work in a pull request says it in
// the text of that.
func (l *landing) closes(ctx context.Context, task *store.Task, p *share) string {
	repo, known := l.r.repoOnHost(p.folder)
	if !known || p.way.ByPull() {
		return ""
	}
	return shipping.Closing(ctx, l.r.place, task, repo, p.folder, p.onto)
}

// keeps returns the record of the work in a share, or nil when none is kept.
func (l *landing) keeps(ctx context.Context, task *store.Task, p *share) *record.Entry {
	if !l.r.choicesOf(l.home).Recorded && !l.r.rules.Of(p.folder).Recorded && len(task.Exceptions) == 0 {
		return nil
	}
	kept := record.For(task.ID, shipping.TitleOf(task))
	kept.By = record.Automation
	if !task.Landing.ByAutomation {
		kept.By = cmp.Or(l.r.place.Copy(p.folder, p.worktree).Author(ctx), "a person")
	}
	kept.Tested, kept.Reviewed, kept.LookedAt = testedBy(p.commands()), reviewedBy(task), lookedAt(task, p.folder)
	for _, e := range task.Exceptions {
		kept.Except = append(kept.Except, e.String())
	}
	return &kept
}

// testedBy names the commands that have tested the work that lands. They run on the commits that
// this is written into, and nothing lands before they have passed.
func testedBy(commands []string) string {
	var by []string
	for _, command := range commands {
		by = append(by, "`"+command+"`")
	}
	return strings.Join(by, ", ")
}

// reviewedBy says what the last review of the work has come to.
func reviewedBy(task *store.Task) string {
	last, ran := task.Reviewed()
	if !ran || last.Outcome != hooks.Passed && last.Outcome != hooks.Failed {
		return "" // one that has not come to its end has found nothing
	}
	passed := 0
	for _, a := range last.Answers {
		if a.Outcome == hooks.Passed {
			passed++
		}
	}
	by := "by an agent"
	if n := len(last.Answers); n > 1 {
		by = fmt.Sprintf("by %d agents", n)
		if passed < n {
			return fmt.Sprintf("%s, %d of %d passed", by, passed, n)
		}
	}
	if last.Outcome == hooks.Failed {
		return by + ", not passed"
	}
	return by + ", passed"
}
