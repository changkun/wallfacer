// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/sentence"
	"latere.ai/x/wallfacer/internal/review"
	"latere.ai/x/wallfacer/internal/store"
)

// A conflict takes three steps, whoever has it. Git tries first, and no agent runs when it
// succeeds. Otherwise an agent resolves the conflict, and the work goes on by itself. Only when
// the agent did more than that, or is not sure, a person looks at the result before others get it.

// askedToLook matches the line by which the prompt for a conflict has the agent ask for a person.
var askedToLook = regexp.MustCompile(`(?m)^[^\w\n]*REVIEW[^\w\n]+(\S.*)$`)

// whyLook returns why a person has to look at how an agent has resolved a conflict, as a sentence,
// or "" when it did nothing else. dir has the result checked out.
func whyLook(ctx context.Context, dir string, c store.LandingConflict) (string, error) {
	left, err := gitbranch.Markers(ctx, dir, c.With, "HEAD")
	if err != nil {
		return "", err
	}
	if len(left) > 0 {
		return fmt.Sprintf("There are still conflict markers in %s.", few(left)), nil
	}
	more, err := gitbranch.Besides(ctx, dir, c.Work, c.With, "HEAD")
	more = slices.DeleteFunc(more, func(file string) bool { return slices.Contains(c.Files, file) })
	if err != nil || len(more) == 0 {
		return "", err
	}
	return fmt.Sprintf("The agent also changed files without a conflict: %s.", few(more)), nil
}

// wantResolved hands work to its person whose agent has resolved a conflict since the work was
// accepted, when they have to look at how. Accepted again it goes on.
func (l *landing) wantResolved(task *store.Task) error {
	c := task.Landing.Conflict
	if c == nil {
		return nil
	}
	dir := task.WorktreePaths[c.Folder]
	if has, err := gitbranch.Has(l.ctx, dir, "HEAD", c.With); err != nil || !has {
		return err // it is not resolved, which git finds out once more
	}
	answer := ""
	if task.Result != nil {
		answer = *task.Result
	}
	name, then := filepath.Base(c.Folder), fmt.Sprintf("Review the changes, then %s.", l.merge())
	var text string
	if asked := askedToLook.FindAllStringSubmatch(answer, -1); len(asked) > 0 {
		text = sentence.All(fmt.Sprintf("The agent resolved a conflict in %s and says: “%s”", name, review.Sentence(asked[len(asked)-1][1])), then)
	} else if why, err := whyLook(l.ctx, dir, *c); err != nil || why == "" {
		return err
	} else {
		text = sentence.All(fmt.Sprintf("The agent resolved a conflict in %s.", name), why, then)
	}
	if said := strings.TrimSpace(askedToLook.ReplaceAllString(answer, "")); said != strings.TrimSpace(answer) {
		l.check("the answer without what it asks", l.store.SetResult(l.ctx, l.id, said)) // that is in the text, and is read once
	}
	return &toPerson{store.LandingStop{Problem: store.ProblemResolved, Text: text}}
}
