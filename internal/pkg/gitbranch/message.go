// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitbranch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"

	"latere.ai/x/pkg/cmdexec"

	"latere.ai/x/wallfacer/internal/pkg/gitpast"
	"latere.ai/x/wallfacer/internal/pkg/gitsettings"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// Messages returns the messages of the commits of the branch in worktree that none of others has,
// the oldest first.
func Messages(ctx context.Context, worktree string, others []string) ([]string, error) {
	list, err := unpublished(ctx, worktree, others)
	messages := make([]string, len(list))
	for i, c := range list {
		messages[i] = c.message
	}
	return messages, err
}

// Reword gives the commits that [Messages] is about these messages, one for each. Each commit from
// the first with another message on is replaced by one with the same files, author and
// time, so nobody else may have it yet. The files and the index stay as they are.
func Reword(ctx context.Context, worktree string, others, messages []string) error {
	list, err := unpublished(ctx, worktree, others)
	if err != nil {
		return err
	}
	if len(messages) != len(list) {
		return fmt.Errorf("there are %d messages for the %d commits in %s", len(messages), len(list), worktree)
	}
	replaced, sign := map[string]string{}, false
	for i, c := range list {
		moved := slices.ContainsFunc(c.parents, func(p string) bool { return replaced[p] != "" })
		if messages[i] == c.message && !moved {
			continue
		}
		if len(replaced) == 0 {
			if sign, err = signs(ctx, worktree); err != nil {
				return err
			}
		}
		if replaced[c.hash], err = c.again(ctx, worktree, messages[i], replaced, sign); err != nil {
			return err
		}
	}
	if len(replaced) == 0 {
		return nil
	}
	_, err = git(ctx, worktree, "reset", "-q", "--soft", replaced[list[len(list)-1].hash])
	return err
}

type unpublishedCommit struct {
	hash                string
	parents             []string
	author, email, date string
	message             string
}

// unpublished returns the commits of the branch that none of others has, each after its
// parents, so the last one is that of the branch.
func unpublished(ctx context.Context, worktree string, others []string) ([]unpublishedCommit, error) {
	at, err := hashes(ctx, worktree, append([]string{"HEAD"}, others...)...)
	var out string
	if err == nil {
		args := []string{"log", "-z", "--reverse", "--topo-order", "--date=raw", "--format=%H%x00%P%x00%an%x00%ae%x00%ad%x00%B", at[0], "--not"}
		out, err = gitpast.Ask(ctx, worktree, append(append(args, at[1:]...), "--")...)
	}
	if err != nil {
		return nil, fmt.Errorf("read the messages of the branch in %s: %w", worktree, err)
	}
	var list []unpublishedCommit
	for f := range slices.Chunk(strings.Split(out, "\x00"), 6) {
		if len(f) == 6 { // the last one is what follows the last commit
			list = append(list, unpublishedCommit{
				hash: strings.TrimSpace(f[0]), parents: strings.Fields(f[1]), author: f[2], email: f[3], date: f[4], message: strings.TrimSpace(f[5]),
			})
		}
	}
	return list, nil
}

// again makes the commit once more, with another message and the parents that have taken the
// place of its own.
func (c unpublishedCommit) again(ctx context.Context, worktree, message string, replaced map[string]string, sign bool) (string, error) {
	args := append(append([]string{"-C", worktree}, workcopy.Identity(ctx, worktree)...), "commit-tree", c.hash+"^{tree}", "-m", message)
	if sign {
		args = append(args, "-S")
	}
	for _, p := range c.parents {
		if now := replaced[p]; now != "" {
			p = now
		}
		args = append(args, "-p", p)
	}
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME="+c.author, "GIT_AUTHOR_EMAIL="+c.email, "GIT_AUTHOR_DATE="+c.date)
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			err = fmt.Errorf("%w: %s", err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("write the message of %s in %s: %w", c.hash, worktree, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// signs reports whether the person has git sign their commits. commit-tree does not look.
func signs(ctx context.Context, worktree string) (bool, error) {
	list, err := gitsettings.Of(ctx, worktree)
	if err != nil {
		return false, fmt.Errorf("find out whether commits in %s are signed: %w", worktree, err)
	}
	return list.IsOn("commit.gpgSign"), nil
}

// Person returns the name that git has for the person, or "" when it has none.
func Person(ctx context.Context, dir string) string {
	args := append(workcopy.Identity(ctx, dir), "var", "GIT_COMMITTER_IDENT")
	ident, err := cmdexec.Git(dir, args...).WithContext(ctx).Output()
	if err != nil {
		return ""
	}
	name, _, _ := strings.Cut(ident, " <")
	return name
}
