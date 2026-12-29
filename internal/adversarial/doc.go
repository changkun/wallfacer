// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package adversarial has reviewers and the agent that did the work debate about it: [Debate] is a
// method of review, see package review.
//
// It is the only package that knows the engine of topos for this, latere.ai/x/topos/adversarial. A
// test of internal/inprocess checks that.
package adversarial

import "runtime"

// Supported is whether debates run on this system. The engine syncs the folders that it writes,
// which Windows refuses.
const Supported = runtime.GOOS != "windows"
