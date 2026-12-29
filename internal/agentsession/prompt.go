// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	_ "embed"
	"log/slog"
	"path/filepath"

	"latere.ai/x/wallfacer/internal/page"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec"
)

// selectSpecSystemPrompt returns the spec-mode prompt prefix
// appropriate for the current workspace state: the "empty" variant when
// no non-archived parseable specs exist across any mounted workspace,
// the "nonempty" variant otherwise. Evaluated per-turn (not cached)
// so archiving or unarchiving a spec takes effect on the very next
// message.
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

// AssemblePrompt layers the per-turn system prompts on top of
// the (already user-message-shaped) base. Final layout:
//
//	[spec_system][chatInstructions][pages][archivedSpecGuard][base]
//
// archivedSpecGuard sits closest to the base because its rail
// ("don't write to this archived spec") is most relevant the moment
// the model reads the user's request. The spec_system prompt wraps
// the whole turn from the outside. Empty layers are skipped, so there is
// no guard for an unfocused or non-archived spec.
// templates has the prompt files of the person, where there are any, and pages
// says where the agent writes what the person wants to look at.
func AssemblePrompt(templates *prompts.Manager, workspaces []string, pages page.Folder, focusedSpec, base string) string {
	out := base
	if guard := archivedSpecGuard(workspaces, focusedSpec); guard != "" {
		out = guard + out
	}
	out = chatInstructions + "\n" + pages.Tell() + "\n\n" + out
	if prefix := selectSpecSystemPrompt(templates, workspaces); prefix != "" {
		out = prefix + "\n\n" + out
	}
	return out
}

// archivedSpecGuard returns a system-prompt prefix to prepend when the focused
// spec is archived, instructing the chat agent to refuse writes. Returns the
// empty string when the spec is not archived or cannot be resolved.
func archivedSpecGuard(workspaces []string, focusedSpec string) string {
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
