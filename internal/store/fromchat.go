// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package store

// ChatOrigin names one proposal of the agent of a chat. It becomes one task, however often
// it is asked for.
//
//ts:export ChatOrigin
type ChatOrigin struct {
	Chat     string `json:"chat"`
	Proposal string `json:"proposal"` // stands for the text that the agent wrote
}
