// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package pullreview has agents read a pull request that anybody can have written, and
// keeps what they found.
//
// The programs that run agents start code from the folder they work in: settings with
// commands, plugins, tools. So no agent works in the files of the pull request. It gets text,
// and asks for more of it with its answer. What it asks for comes out of the repository of
// git at one commit, so nothing else of the computer can be reached.
//
// The package knows git, a prompt and an answer, and neither the board nor the host.
package pullreview
