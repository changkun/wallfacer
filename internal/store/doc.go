// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package store keeps the tasks of one workspace: all of them in memory, and each
// one in a directory of its own on disk.
//
// A change is on disk before it is visible, and a file is replaced as a whole.
// What happened to a task is a list of events that only grows. [Store.Subscribe]
// tells of every change, with a number that lets a reader who was away catch up.
// The transitions between the states of a task are checked here.
//
// After a change to the fields of [Task], run go generate, which writes the
// function that copies one.
package store
