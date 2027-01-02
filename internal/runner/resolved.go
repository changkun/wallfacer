// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/sentence"
	"latere.ai/x/wallfacer/internal/review"
	"latere.ai/x/wallfacer/internal/store"
)

// A conflict takes three steps, whoever has it. Git tries first, and no agent runs when it
// succeeds. Otherwise an agent resolves the conflict, and the work goes on by itself. Only when
// the agent did more than that, or is not sure, a person looks at the result before others get it.

// askedToLook matches the line by which the prompt for a conflict has the agent ask for a person.
var askedToLook = regexp.MustCompile(`(?m)^[^\w\n]*REVIEW[^\w\n]+(\S.*)$`)

// wantNoMarkers sends the work of a share back to its agent when a conflict is in it as git has
// written it, however it came there and whoever has accepted the work.
func (l *landing) wantNoMarkers(ctx context.Context, p *share) error {
	if p.plain || p.empty || p.published || l.byMerge { // whoever merged it on the host has others to ask
		return nil
	}
	files, err := l.r.place.Copy(p.folder, p.worktree).Marked(ctx, p.base)
	if err != nil {
		return err
	}
	return stillMarked(p.worktree, files, nil)
}

// stillMarked has the agent of a task take away what it has left of a conflict in some files, if
// there are any. c is the conflict that it was to resolve, as far as that is known.
func stillMarked(dir string, files []string, c *store.LandingConflict) error {
	if len(files) == 0 {
		return nil
	}
	return &toAgent{
		From: store.Sender{Kind: store.FromWallfacer}, About: store.AboutConflict,
		Text: fmt.Sprintf("Your work cannot be merged yet, because a conflict is not resolved. Your commits in %s still have the markers of git "+
			"(`<<<<<<<`, `=======` and `>>>>>>>`) in these files:\n\n- %s\n\n"+
			"Read each of them, understand both sides of every conflict, and write the correct merged result without any marker. Keep what both sides are for. "+
			"Then commit the files on the branch that you are on. Do not rebase, merge, push or switch branches.",
			dir, strings.Join(files, "\n- ")),
		note: fmt.Sprintf("There are still conflict markers in %s.", few(files)), detail: strings.Join(files, "\n"),
		conflict: c,
	}
}

// wantResolved looks at work whose agent was to resolve a conflict since the work was accepted. With
// markers of it left, the agent goes on. When the person has to look at how it was resolved, the
// work goes to them, and accepted again it goes on.
func (l *landing) wantResolved(task *store.Task) error {
	c := task.Landing.Conflict
	if c == nil {
		return nil
	}
	dir := task.WorktreePaths[c.Folder]
	copied := l.r.place.Copy(c.Folder, dir)
	done, left, err := copied.Resolved(l.ctx, *c)
	if err != nil || !done {
		return err // when it is not resolved, git finds that out once more
	}
	if err := stillMarked(dir, left, c); err != nil {
		return err
	}
	answer := ""
	if task.Result != nil {
		answer = *task.Result
	}
	name, then := filepath.Base(c.Folder), fmt.Sprintf("Review the changes, then %s.", l.merge())
	var text string
	if asked := askedToLook.FindAllStringSubmatch(answer, -1); len(asked) > 0 {
		text = sentence.All(fmt.Sprintf("The agent resolved a conflict in %s and says: “%s”", name, review.Sentence(asked[len(asked)-1][1])), then)
	} else if more, err := copied.Besides(l.ctx, *c); err != nil || len(more) == 0 {
		return err
	} else {
		why := fmt.Sprintf("The agent also changed files without a conflict: %s.", few(more))
		text = sentence.All(fmt.Sprintf("The agent resolved a conflict in %s.", name), why, then)
	}
	if said := strings.TrimSpace(askedToLook.ReplaceAllString(answer, "")); said != strings.TrimSpace(answer) {
		l.check("the answer without what it asks", l.store.SetResult(l.ctx, l.id, said)) // that is in the text, and is read once
	}
	return &toPerson{store.LandingStop{Problem: store.ProblemResolved, Text: text}}
}
