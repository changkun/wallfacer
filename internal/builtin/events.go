// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"latere.ai/x/pkg/llmdialect/ir"
	"latere.ai/x/pkg/llmdialect/lux"
	topos "latere.ai/x/topos/harness"
	"latere.ai/x/topos/harness/tools"
	"latere.ai/x/topos/models"
	"latere.ai/x/topos/session"

	"latere.ai/x/wallfacer/internal/harness"
)

// toolNames are the names that the tools have in Claude Code. The console shows the steps of
// every program in the same words.
var toolNames = map[string]string{
	tools.NameRead: "Read", tools.NameWrite: "Write", tools.NameEdit: "Edit", tools.NameBash: "Bash",
	tools.NameGrep: "Grep", tools.NameGlob: "Glob", tools.NameWebFetch: "WebFetch", tools.NameTodo: "TodoWrite",
}

// watcher tells what is added to a conversation while the agent works.
type watcher struct {
	store session.Store
	id    string
	tell  func(...harness.Event)
	stop  context.CancelFunc
	done  sync.WaitGroup

	from uint64 // the number of the next entry
	seen account
}

// account is what a run has come to so far.
type account struct {
	entries []session.Event
	used    harness.Usage
	why     *session.SessionError // the last one
}

func watch(ctx context.Context, store session.Store, talk session.Session, tell func(...harness.Event)) *watcher {
	ctx, stop := context.WithCancel(ctx)
	w := &watcher{store: store, id: talk.ID, tell: tell, stop: stop, from: talk.LastSeq + 1}
	entries, err := store.Watch(ctx, w.id, w.from)
	if err != nil { // then all is told at the end
		return w
	}
	w.done.Go(func() {
		for e := range entries {
			w.take(e)
		}
	})
	return w
}

// end tells what is left once the agent does nothing any more, and returns the account.
func (w *watcher) end(ctx context.Context) (account, error) {
	w.stop()
	w.done.Wait()
	rest, err := w.store.Events(ctx, w.id, w.from, 0)
	for _, e := range rest {
		w.take(e)
	}
	return w.seen, err
}

func (w *watcher) take(e session.Event) {
	if e.Seq < w.from {
		return
	}
	w.from = e.Seq + 1
	w.seen.entries = append(w.seen.entries, e)
	w.tell(w.seen.read(e)...)
}

// read turns an entry of the conversation into events. One that says nothing about the work
// has none, and so has one that cannot be read: it is in the conversation all the same.
func (a *account) read(e session.Event) []harness.Event {
	switch e.Type {
	case session.TypeAgentMessage:
		var said session.AgentMessage
		if e.Decode(&said) != nil {
			return nil
		}
		return words(said.Message.Blocks)
	case session.TypeAgentToolUse:
		var use session.AgentToolUse
		if e.Decode(&use) != nil {
			return nil
		}
		return []harness.Event{{Kind: harness.KindToolCallStart, Tool: &harness.ToolCall{
			ID: use.ToolUseID, Name: cmp.Or(toolNames[use.Name], use.Name), Input: use.Input,
		}}}
	case session.TypeToolResult:
		var result session.ToolResult
		if e.Decode(&result) != nil {
			return nil
		}
		tool := &harness.ToolCall{ID: result.ToolUseID}
		if text := textOf(result.Content); result.IsError || exitCode(result) != 0 {
			tool.Error = cmp.Or(harness.Shorten(text), "failed")
		} else {
			tool.Output = harness.Shorten(strings.TrimSuffix(text, "\nExit code: 0"))
		}
		return []harness.Event{{Kind: harness.KindToolCallEnd, Tool: tool}}
	case session.TypeModelRequest:
		var request session.ModelRequest
		if e.Decode(&request) != nil || request.Usage == nil {
			return nil
		}
		used := usageOf(request)
		a.used = a.used.Plus(used)
		return []harness.Event{{Usage: &used}}
	case session.TypeContextCompacted:
		return []harness.Event{{Subtype: harness.Shortened}}
	case session.TypeSessionError:
		var why session.SessionError
		if e.Decode(&why) == nil {
			a.why = &why
		}
	}
	return nil
}

// words returns what the agent thinks and says in a message. The tools in it have entries of
// their own.
func words(blocks []lux.Block) []harness.Event {
	var events []harness.Event
	for _, b := range blocks {
		switch {
		case b.Type == ir.BlockText && b.Text != "":
			events = append(events, harness.Event{Kind: harness.KindAssistantText, Text: b.Text})
		case b.Type == ir.BlockThinking && b.Text != "":
			events = append(events, harness.Event{Kind: harness.KindThinking, Text: b.Text})
		}
	}
	return events
}

// exitCode returns that of a command, and 0 for the other tools. To Topos, a command that failed
// is a tool that worked.
func exitCode(result session.ToolResult) int {
	var meta tools.Meta
	if len(result.Meta) == 0 || session.Unmarshal(result.Meta, &meta) != nil || meta.ExitCode == nil {
		return 0
	}
	return *meta.ExitCode
}

func textOf(blocks []lux.Block) string {
	var parts []string
	for _, b := range blocks {
		if b.Type == ir.BlockText {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func usageOf(request session.ModelRequest) harness.Usage {
	count := func(n *int64) int {
		if n == nil {
			return 0
		}
		return int(*n)
	}
	figures := models.FromLux(*request.Usage)
	return harness.Usage{
		InputTokens: int(figures.Input), OutputTokens: int(figures.Output),
		CacheReadTokens: count(figures.CacheRead), CacheCreationTokens: count(figures.CacheWrite),
		CostUSD: float64(count(request.CostUSDMicro)) / 1e6,
	}
}

// with adds what was used to the end of a run.
func (a *account) with(e harness.Event) harness.Event {
	e.Usage = &a.used
	return e
}

// quoting is a sentence with the words of the provider after it.
func quoting(said, provider string) string {
	if provider == "" {
		return said
	}
	return said + " " + fmt.Sprintf("The provider says: “%s”", provider)
}

// end returns how the run has ended. Only an agent that has come to its end by itself has a
// result: whatever else stopped it, the work is not done.
func (a *account) end(out topos.Outcome) harness.Event {
	answer := session.FinalText(a.entries, "")
	switch out.StopReason {
	case session.StopEndTurn, session.StopCompleted:
		return a.with(harness.Event{Kind: harness.KindResult, Text: answer, StopReason: "end_turn"})
	case session.StopOutputLimit: // Wallfacer has it go on
		return a.with(harness.Event{Kind: harness.KindResult, Text: answer, StopReason: "max_tokens"})
	}
	e := harness.Event{Kind: harness.KindError, Text: fmt.Sprintf("The agent stopped before it was done (%s).", out.StopReason), StopReason: string(out.StopReason)}
	if a.why == nil {
		return a.with(e)
	}
	e.Text, e.Detail = strings.TrimPrefix(a.why.Message, "models: "), a.why.Detail
	status := 0
	_, _ = fmt.Sscanf(a.why.Detail, "HTTP %d", &status) // stays 0 for what is no answer
	switch {
	case out.StopReason == session.StopBudget || models.SpendCode(a.why.Code):
		e.Text, e.Subtype = "The money or the quota of this key is used up.", harness.AccountLimit
	case status == http.StatusTooManyRequests:
		e.Text, e.Subtype = quoting("The key is at its rate limit.", e.Text), harness.AccountLimit
	case a.why.Code == topos.CodeModelBusy:
		e.Text, e.Subtype = "The provider of the model is overloaded or does not answer.", harness.AccountLimit
	case status == http.StatusUnauthorized:
		e.Text = quoting("The API key was refused. Check it in Settings › Models.", e.Text)
	}
	return a.with(e)
}

// failed is the end of a run that could not begin or go on.
func failed(err error) harness.Event {
	e := harness.Event{Kind: harness.KindError, Text: sentence(err)}
	switch {
	case errors.Is(err, errLost):
		e.Subtype = harness.SessionLost
	case errors.Is(err, errNoKey):
		e.Subtype = harness.NoKey
	}
	return e
}

// sentence returns an error as a person reads it.
func sentence(err error) string {
	text := err.Error()
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:] + "."
}

var errLost = errors.New("this conversation is not on this computer any more")
