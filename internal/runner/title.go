// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/logger"
)

// parseTitle returns the title without the quotes that agents put around it.
func parseTitle(answer string) (any, error) {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(answer), `"'`)), nil
}

// GenerateTitle runs a lightweight container to produce a 2-5 word
// title summarizing the task prompt, then persists it via the store.
func (r *Runner) GenerateTitle(taskID uuid.UUID, prompt string) {
	task, err := r.taskStore(taskID).GetTask(r.shutdownCtx, taskID)
	if err != nil {
		logger.Runner.Warn("GenerateTitle get task failed", "task", taskID, "error", err)
		return
	}
	if task.Title != "" {
		return
	}
	if err := r.taskStore(taskID).UpdateTaskTitleGenerating(r.shutdownCtx, taskID, true); err != nil {
		logger.Runner.Warn("title generation: publish start failed", "task", taskID, "error", err)
		return
	}
	defer func() {
		if err := r.taskStore(taskID).UpdateTaskTitleGenerating(r.shutdownCtx, taskID, false); err != nil {
			logger.Runner.Warn("title generation: publish finish failed", "task", taskID, "error", err)
		}
	}()

	titlePrompt := r.promptsMgr.Title(prompt)
	res, err := r.runAgent(r.shutdownCtx, agents.Title, task, titlePrompt, runAgentOpts{
		SmallModel: true,
	})
	if err != nil {
		logger.Runner.Warn("title generation failed", "task", taskID, "error", err)
		return
	}

	title, _ := res.Parsed.(string)
	if title == "" {
		logger.Runner.Warn("title generation: blank result", "task", taskID)
		return
	}
	if err := r.taskStore(taskID).UpdateTaskTitle(r.shutdownCtx, taskID, title); err != nil {
		logger.Runner.Warn("title generation: store update failed", "task", taskID, "error", err)
	}
}

// GenerateAgentSessionTitle produces a short (2–5 word) title for an agent session
// chat thread from its opening user message, using the lightweight title model.
// Task-free, like GenerateCommitMessage: it records no spans or usage. A blank
// model response returns ("", nil) and should be treated as "no title".
func (r *Runner) GenerateAgentSessionTitle(ctx context.Context, firstUserMessage string) (string, error) {
	if strings.TrimSpace(firstUserMessage) == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	sb := r.sandboxFromEnvForActivity(activityTitle)
	if sb == "" {
		sb = harness.Claude
	}
	out, err := r.ask(ctx, sb, agentRun{
		role:   "planttitle",
		prompt: r.promptsMgr.Title(firstUserMessage),
		labels: map[string]string{"wallfacer.task.activity": "title_planning"},
		model:  r.titleModelFromEnvForSandbox,
	}, true)
	if err != nil {
		return "", err
	}
	title, err := parseTitle(out.Result)
	if err != nil {
		return "", err
	}
	return title.(string), nil //nolint:errcheck // parseTitle returns nothing else
}
