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
	// Timeout ends a single run. A role without one runs as long as its task may.
	Timeout time.Duration
	// Workspace is set for a role that works in the task's folders. The others
	// only read their prompt.
	Workspace bool
	// Parse turns the agent's answer into the value the caller uses.
	Parse func(answer string) (any, error)
}

var agentBindings = map[string]agentBinding{
	agents.Title.Slug:          {Activity: activityTitle, Timeout: constants.TitleAgentTimeout, Parse: parseTitle},
	agents.Oversight.Slug:      {Activity: activityOversight, Timeout: constants.OversightAgentTimeout, Parse: parseOversight},
	agents.CommitMessage.Slug:  {Activity: activityCommitMessage, Timeout: constants.CommitMessageAgentTimeout, Parse: parseCommitMessage},
	agents.Implementation.Slug: {Activity: activityImplementation, Workspace: true, Parse: plainAnswer},
	agents.Testing.Slug:        {Activity: activityTesting, Workspace: true, Parse: plainAnswer},
}

// bindingFor returns the binding of a built-in role. A role the user wrote is
// treated like the implementation: it gets the task's folders when it asks for
// a part of the workspace, and its answer is handed on as it is.
func bindingFor(role AgentRole) agentBinding {
	if b, ok := agentBindings[role.Slug]; ok {
		return b
	}
	usesFolders := slices.Contains(role.Capabilities, agents.CapWorkspaceRead) || slices.Contains(role.Capabilities, agents.CapWorkspaceWrite)
	return agentBinding{Activity: activityImplementation, Workspace: usesFolders, Parse: plainAnswer}
}

func plainAnswer(answer string) (any, error) { return answer, nil }
