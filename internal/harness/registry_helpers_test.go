// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import "io"

// Read returns what is known of a run from the whole output of a program.
func Read(program ID, output string) Output {
	l := Listen(program, io.Discard)
	_, _ = io.WriteString(l, output) // a Listener takes everything
	l.End()
	return l.Output
}

// snapshotForTest returns a copy of the current registry and replaces it
// with an empty one. Pair with restoreForTest in a t.Cleanup so a test
// that mutates the global registry does not pollute sibling tests (the
// init-time claude/codex registrations would otherwise be lost).
func snapshotForTest() map[ID]Harness {
	registryMu.Lock()
	defer registryMu.Unlock()
	prev := registry
	registry = map[ID]Harness{}
	return prev
}

// restoreForTest puts back a registry captured by snapshotForTest.
func restoreForTest(prev map[ID]Harness) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry = prev
}
