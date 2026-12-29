// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/logger"
)

// parseTitle returns the title without the quotes that agents put around it.
func parseTitle(answer string) (any, error) {
	return strings.TrimSpace(strings.Trim(strings.TrimSpace(answer), `"'`)), nil
}

// GenerateTitle has an agent write a title of a few words for a task that has none.
func (r *Runner) GenerateTitle(taskID uuid.UUID, prompt string) {
	if err := r.giveTitle(taskID, prompt); err != nil {
		logger.Runner.Warn("no title", "task", taskID, "error", err)
	}
}

func (r *Runner) giveTitle(taskID uuid.UUID, prompt string) error {
	t := r.record(taskID)
	task, err := t.read()
	if err != nil {
		return err
	}
	if task.Title != "" {
		return nil
	}
	if err := t.store.UpdateTaskTitleGenerating(t.ctx, taskID, true); err != nil {
		return fmt.Errorf("store that a title is written: %w", err)
	}
	defer func() {
		t.check("that no title is written any more", t.store.UpdateTaskTitleGenerating(t.ctx, taskID, false))
	}()

	res, err := r.runAgent(r.shutdownCtx, agents.Title, task, r.promptsMgr.Title(prompt), runAgentOpts{})
	if err != nil {
		return err
	}
	title, _ := res.Parsed.(string)
	if title == "" {
		return errors.New("the agent answered with nothing")
	}
	if err := t.store.UpdateTaskTitle(t.ctx, taskID, title); err != nil {
		return fmt.Errorf("store the title: %w", err)
	}
	return nil
}

// GenerateAgentSessionTitle produces a short (2–5 word) title for an agent session
// chat thread from its opening user message, using the lightweight title model.
// Task-free, like GenerateCommitMessage: it records no spans or usage. A blank
// model response returns ("", nil) and should be treated as "no title".
func (r *Runner) GenerateAgentSessionTitle(ctx context.Context, folders []string, firstUserMessage string) (string, error) {
	if strings.TrimSpace(firstUserMessage) == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	out, err := r.ask(ctx, r.settings().ChoiceFor(activityTitle), agentRun{
		role:   "planttitle",
		prompt: r.promptsMgr.Title(firstUserMessage), folders: folders,
		labels: map[string]string{"wallfacer.task.activity": "title_planning"}, need: needOf(agents.Title, nil),
	})
	if err != nil {
		return "", err
	}
	title, err := parseTitle(out.Answer)
	if err != nil {
		return "", err
	}
	return title.(string), nil //nolint:errcheck // parseTitle returns nothing else
}
