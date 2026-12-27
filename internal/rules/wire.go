// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package rules

// FrameRules is the type of the message with which a server tells a computer that there may
// be other rules. The computer asks for them then.
const FrameRules = "rules"

// Report is what a computer says when it asks for the rules.
type Report struct {
	Number  int64  `json:"number"`  // of the rules that it has, or 0
	Version string `json:"version"` // of Wallfacer
}

// Given are the rules as a server gives them to the computer of a member.
type Given struct {
	// Number is another one after each change. It is 0 while no owner has said anything.
	Number       int64  `json:"number"`
	Organization string `json:"organization"` // its name
	Owner        bool   `json:"owner"`        // the member is one
	Rules        Rules  `json:"rules"`
}
