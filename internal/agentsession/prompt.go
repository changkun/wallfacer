// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	_ "embed"
	"log/slog"
	"path/filepath"
	"strings"

	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
)

// selectSpecSystemPrompt returns the spec-mode prompt prefix
// appropriate for the current workspace state: the "empty" variant when
// no non-archived parseable specs exist across any mounted workspace,
// the "nonempty" variant otherwise. It is asked for every message, so that
// archiving or unarchiving a spec takes effect on the very next one.
//
// Archived specs do not count toward the non-empty condition: a repo
// where every spec has been archived still reads as "empty" from the
// agent's perspective, keeping the `/spec-new` encouragement active.
// Unparseable spec files (broken frontmatter) are silently dropped by
// BuildTree and therefore also don't count.
func selectSpecSystemPrompt(templates *prompts.Manager, workspaces []string) string {
	for _, ws := range workspaces {
		tree, err := spec.BuildTree(filepath.Join(ws, "specs"))
		if err != nil {
			// BuildTree already returns (empty tree, nil) when specs/ is
			// absent (os.IsNotExist), so any error here is a genuine I/O
			// failure (permission denied, EIO, etc.). Defaulting to the
			// empty-variant prompt would falsely signal "no specs" and
			// invite the agent to scaffold against an unknown tree —
			// safer to assume non-empty and surface the failure in logs.
			slog.Warn("agentsession: spec tree read failed; defaulting to nonempty prompt",
				"workspace", ws, "err", err)
			return templates.SpecSystemNonempty()
		}
		for _, node := range tree.All {
			if node.Value == nil {
				continue
			}
			if node.Value.Status == spec.StatusArchived {
				continue
			}
			return templates.SpecSystemNonempty()
		}
	}
	return templates.SpecSystemEmpty()
}

// chatInstructions say what the console makes of an answer, and how the agent proposes a
// task. The console reads the blocks, so a person cannot replace this text.
//
//go:embed chat.md
var chatInstructions string

// AboutSpecs returns what the agent of a chat is told that can be about specs. templates has the
// prompt files of the person, where there are any.
func AboutSpecs(templates *prompts.Manager, workspaces []string) Instructions {
	return Instructions{
		{About: "chat", Text: chatInstructions},
		{About: "specs", Text: selectSpecSystemPrompt(templates, workspaces)},
	}
}

// AboutFolders names the folders of a workspace that has several, because the program of an
// agent only knows the one that it was started in.
func AboutFolders(folders []string) Instruction {
	about := Instruction{About: "folders"}
	if len(folders) > 1 {
		about.Text = "The workspace has these folders, and what the person asks can be about any of them:\n\n- " + strings.Join(folders, "\n- ") +
			"\n\nYou work in the first one. Look for the others at their whole path."
	}
	return about
}

// ArchivedSpecGuard returns what stands before a message about an archived spec: the agent writes
// nothing to it. It belongs to the message, because the next one can be about another spec, or
// the spec is brought back. It is empty when the spec is not archived or cannot be resolved.
func ArchivedSpecGuard(workspaces []string, focusedSpec string) string {
	if focusedSpec == "" {
		return ""
	}
	f, found := spec.Find(workspaces, focusedSpec)
	if !found {
		return ""
	}
	if s, err := f.Read(); err != nil || s.Status != spec.StatusArchived {
		return ""
	}
	return "This spec is archived and read-only, so do not write to or modify it. " +
		"If the user asks for changes, tell them to unarchive the spec first " +
		"(Unarchive button in the focused view).\n\n"
}
