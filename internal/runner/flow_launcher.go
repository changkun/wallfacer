// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"fmt"

	"latere.ai/x/wallfacer/internal/store"
)

// RunAgent runs one step of a flow: the agent with the given slug on prompt. It
// is what the flow engine calls. The result is what the role's answer is parsed
// into, which is the plain text for all roles that write prose.
func (r *Runner) RunAgent(ctx context.Context, slug string, task *store.Task, prompt string) (any, error) {
	role, ok := r.agents.get().Get(slug)
	if !ok {
		return nil, fmt.Errorf("runner: unknown agent slug %q", slug)
	}
	res, err := r.runAgent(ctx, role, task, prompt, runAgentOpts{})
	if err != nil {
		return nil, err
	}
	return res.Parsed, nil
}
