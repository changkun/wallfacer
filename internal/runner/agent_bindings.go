// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/constants"
	"latere.ai/x/wallfacer/internal/store"
)

// agentBinding is what the runner does with a role beyond its descriptor.
type agentBinding struct {
	// Activity selects the harness settings that apply, and names the use of
	// tokens in the task's accounts.
	Activity store.SandboxActivity
	// Timeout ends a single run. A role without one runs until it is done.
	Timeout time.Duration
	// Workspace is set for a role that works in the task's folders.
	Workspace bool
	// OnlyAnswers is set for a role whose prompt has all that it needs. It gets no tool: the
	// description of the tools is many times as long as such a prompt.
	OnlyAnswers bool
	// ReadsOnly is set for a role that changes no file. Its harness is told so, and most of
	// them still let it run commands.
	ReadsOnly bool
	// Parse turns the agent's answer into the value the caller uses.
	Parse func(answer string) (any, error)
}

var agentBindings = map[string]agentBinding{
	agents.Title.Slug:          {Activity: activityTitle, Timeout: constants.TitleAgentTimeout, OnlyAnswers: true, Parse: parseTitle},
	agents.Oversight.Slug:      {Activity: activityOversight, Timeout: constants.OversightAgentTimeout, Parse: parseOversight},
	agents.CommitMessage.Slug:  {Activity: activityCommitMessage, Timeout: constants.CommitMessageAgentTimeout, OnlyAnswers: true, Parse: parseCommitMessage},
	agents.Implementation.Slug: {Activity: activityImplementation, Workspace: true, Parse: plainAnswer},
	agents.Testing.Slug:        {Activity: activityTesting, Workspace: true, Parse: plainAnswer},
}

// bindingFor returns the binding of a built-in role. A role the user wrote is
// treated like the implementation: it gets the task's folders when it asks for
// a part of the workspace, changes them only when it asks for that, and its answer is handed
// on as it is.
func bindingFor(role AgentRole) agentBinding {
	if b, ok := agentBindings[role.Slug]; ok {
		return b
	}
	reads, writes := slices.Contains(role.Capabilities, agents.CapWorkspaceRead), slices.Contains(role.Capabilities, agents.CapWorkspaceWrite)
	return agentBinding{Activity: activityImplementation, Workspace: reads || writes, ReadsOnly: !writes, Parse: plainAnswer}
}

func plainAnswer(answer string) (any, error) { return answer, nil }
