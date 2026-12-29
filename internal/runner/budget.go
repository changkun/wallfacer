// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"fmt"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/agents"
	"latere.ai/x/wallfacer/internal/pkg/money"
	"latere.ai/x/wallfacer/internal/store"
)

// used is what a task has used, beside its budget.
type used struct {
	budget store.Budget
	worked time.Duration
	spent  store.TaskUsage
	// An agent works that has not told what it uses.
	costOpen, tokensOpen bool
}

func usedOf(task *store.Task) used {
	return used{budget: task.Budget, worked: task.Worked(), spent: task.Usage}
}

// lines returns the content of the file for the agents.
func (u used) lines() string {
	without := func(open bool) string {
		if open {
			return ", without this turn"
		}
		return ""
	}
	return fmt.Sprintf("time: %s\ncost: %s%s\ntokens: %s%s\n",
		u.time(), u.cost(), without(u.costOpen), u.tokens(), without(u.tokensOpen))
}

func (u used) time() string {
	worked := int(u.worked / time.Minute)
	if u.budget.Minutes == 0 {
		return minutes(worked)
	}
	return fmt.Sprintf("%d of %s", worked, minutes(u.budget.Minutes))
}

func (u used) cost() string {
	if u.budget.CostUSD == 0 {
		return money.Dollars(u.spent.CostUSD)
	}
	return money.Dollars(u.spent.CostUSD) + " of " + money.Dollars(u.budget.CostUSD)
}

func (u used) tokens() string {
	if u.budget.Tokens == 0 {
		return count(u.spent.AllInputTokens())
	}
	return count(u.spent.AllInputTokens()) + " of " + count(u.budget.Tokens)
}

// up reports whether a part of the budget is used up.
func (u used) up() bool {
	return u.budget.Minutes > 0 && int(u.worked/time.Minute) >= u.budget.Minutes ||
		u.budget.CostUSD > 0 && u.spent.CostUSD >= u.budget.CostUSD ||
		u.budget.Tokens > 0 && u.spent.AllInputTokens() >= u.budget.Tokens
}

// sentence tells an agent how much is used before its turn.
func (u used) sentence() string {
	parts := partsOf(u.budget, u.time(), u.cost(), u.tokens())
	if u.up() {
		return "The budget of this task is used up: " + parts + ". Bring the work to an end that can be kept, and say what is left to do."
	}
	return "Used of the budget of this task: " + parts + "."
}

// tellOfBudget adds to a prompt what the agent has to know of the budget of the task: what is used
// when somebody has worked on it before, and what the budget is when the agent is new to
// the task. What is used stands last, because it is different each time: what comes before it can
// then be read from the cache of the model, and a message keeps its first word, which can be a
// command. Without a budget the prompt stays as it is. The tester hears nothing of it, because
// it judges the work and does not plan it.
func (x *taskRun) tellOfBudget(w *worker, prompt string, isNew bool, turn int) string {
	task, err := x.read()
	if err != nil {
		x.check("the budget of a task", err)
		return prompt
	}
	if w.role.Slug == agents.Testing.Slug || task.Budget == (store.Budget{}) {
		return prompt
	}
	soFar, about := "", ""
	if turn > 1 || task.WorkedMS > 0 {
		soFar = usedOf(task).sentence()
	}
	if prompt == "" {
		prompt = goOnPrompt
	}
	if isNew {
		about = fmt.Sprintf(`This task has a budget of about %s. It is a guide, and nothing stops you when it is used up. How much is used stands in %s, which is kept up to date while you work. Look there before you begin something large. When little is left, finish what you have begun so that it can be kept, and say what is left to do.`,
			partsOf(task.Budget, minutes(task.Budget.Minutes), money.Dollars(task.Budget.CostUSD), count(task.Budget.Tokens)), x.r.folderOf(x.id).budget())
	}
	return paragraphs(prompt, about, soFar)
}

// partsOf lists those parts that have a budget.
func partsOf(b store.Budget, minutes, cost, tokens string) string {
	var parts []string
	if b.Minutes > 0 {
		parts = append(parts, minutes)
	}
	if b.CostUSD > 0 {
		parts = append(parts, cost)
	}
	if b.Tokens > 0 {
		parts = append(parts, tokens+" tokens")
	}
	if last := len(parts) - 1; last > 0 {
		return strings.Join(parts[:last], ", ") + " and " + parts[last]
	}
	return strings.Join(parts, "")
}

func minutes(n int) string {
	if n == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", n)
}

// count writes a number of tokens as short as an agent needs it.
func count(n int) string {
	switch {
	case n >= 1_000_000:
		return strings.Replace(fmt.Sprintf("%.1f million", float64(n)/1e6), ".0 ", " ", 1)
	case n >= 10_000:
		return fmt.Sprintf("%d thousand", n/1000)
	}
	return fmt.Sprint(n)
}
