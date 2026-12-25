// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package runner runs the agents of a task as processes on the host and brings
// their work into the task's repositories.
//
// A task works in one worktree per repository, on a branch of its own. A
// workspace folder that is no repository, or one without a commit, gets a copy
// that is a repository. [Runner.RunBackground] sets the worktrees up and runs
// the agent turn by turn; [Runner.Land] brings the result in. Titles,
// oversight summaries, commit messages, drift checks and reviews are short
// agent runs of their own.
//
// # What happens to the work
//
// The work of a task that was accepted stands in a line, and lands when no
// earlier work is on its way into one of the same repositories. A landing commits
// in every worktree, puts the branches onto the newest commits of their targets,
// runs the check of the workspace, publishes, and moves the branches of this
// computer. Nothing is published before all repositories are ready.
//
// A landing waits for no agent and no person. What stops it leaves the line, to
// the agent as a message or to the person with a reason. Only what is wrong with a
// repository itself stops the line there, see [Question]. Accepted work never
// fails, no push is forced, and a person's uncommitted changes are not touched.
//
// Until every repository has the work, no worktree and no branch is removed. A
// landing that was cut off begins again with its first step, and each step asks
// git what is there.
package runner
