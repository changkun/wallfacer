// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import "latere.ai/x/wallfacer/internal/spec"

// Start is a command that an empty chat offers, because it fits what is there.
//
//ts:export ChatStart
type Start struct {
	Command Command `json:"command"`
	Files   int     `json:"files,omitzero"` // how many are changed and not committed, when it is about them
}

// Folders is what is known of the folders of a workspace without asking an agent.
type Folders struct {
	Code    bool // there is some
	Changed int  // files that are not committed
	Chatted bool // somebody has asked something here before
}

// mostStarts is how many an empty chat has room for.
const mostStarts = 4

// Starts returns the ways to begin a chat about the workspace, the best first.
func (r *CommandRegistry) Starts(there Folders) []Start {
	var names []string
	if there.Changed > 0 && there.Code {
		names = append(names, "review")
	}
	if there.Code {
		if !there.Chatted {
			names = append(names, "explain")
		}
		names = append(names, "find-bug", "next")
	} else {
		names = append(names, "begin")
	}
	starts := r.starts(append(names, "create"))
	for i := range starts {
		if starts[i].Command.Name == "review" {
			starts[i].Files = there.Changed
		}
	}
	return starts
}

// StartsAbout returns the ways to begin a chat about a spec.
func (r *CommandRegistry) StartsAbout(status spec.Status) []Start {
	switch status {
	case spec.StatusValidated:
		return r.starts([]string{"dispatch", "break-down", "impact"})
	case spec.StatusArchived:
		return r.starts([]string{"summarize"})
	case spec.StatusTesting, spec.StatusComplete:
		return r.starts([]string{"review-impl", "summarize"})
	default:
		return r.starts([]string{"break-down", "impact", "refine"})
	}
}

func (r *CommandRegistry) starts(names []string) []Start {
	starts := make([]Start, min(len(names), mostStarts))
	for i := range starts {
		starts[i].Command = r.commands[names[i]].Command
	}
	return starts
}
