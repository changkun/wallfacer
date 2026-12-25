// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package runner runs the agents of a task as processes on the host and brings
// their work into the task's repositories.
//
// A task works in one worktree per repository, on a branch of its own. A
// workspace folder that is no repository, or one without a commit, gets a copy
// that is a repository. [Runner.RunBackground] sets the worktrees up and runs
// the agent turn by turn; [Runner.Commit] brings the result in. Titles,
// oversight summaries, commit messages, drift checks and reviews are short
// agent runs of their own.
//
// # What happens to the work
//
// The work of a task goes into all of its repositories or into none, up to the
// merge. Commit first checks every worktree, then stages and commits all of
// them, then rebases every branch, and moves the main branches only when all
// of that went through. A repository that is missing, cannot be read or
// refuses a step ends the commit with an error that names it and git's answer.
//
// The merges themselves happen one after the other and are not undone. When
// one fails after another succeeded, the error names the repositories that
// hold the work already, their commits are stored, and committing the task
// again goes on with the rest.
//
// Until every repository has the work, no worktree and no branch is removed.
package runner
