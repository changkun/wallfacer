// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func init() {
	Register(&claudeHarness{})
}

// claudeHarness adapts the `claude` CLI to the canonical Harness contract.
type claudeHarness struct{}

// ID returns harness.Claude.
func (claudeHarness) ID() ID { return Claude }

// Launch returns the arguments of claude for a request. The argv shape is:
//
//	claude --dangerously-skip-permissions
//	       -p <prompt> --verbose --output-format stream-json
//	       [--model <model>] [--resume <session> [--fork-session]]
//	       [--disallowedTools Write,Edit,…]   (Permission ReadOnly, NoHelpers)
//	       --settings {"showThinkingSummaries":true}
//
// Without that setting a thought comes without a text. A version that does not know the
// setting leaves it alone.
//
// With PermissionNone it begins with -p --tools "" --strict-mcp-config, and the
// prompt is on the input. PermissionLook names the tools that read instead; without the flag
// for permissions these reach no file outside of the working folder. Any other agent that only
// reads keeps the shell, with which it could
// still write: nothing but its own tools for files is taken away. In a copy of a session it
// has no shell either, because that works in the folder of the task. A copy keeps the names of
// its tools and is refused their use, by a rule for every path and every command: to take a tool
// away changes what stands before the conversation, and the model would then read none of it
// from its cache. The rule for Edit holds for every tool that writes files.
//
// The `--dangerously-skip-permissions` flag is required when claude runs in a
// piped non-TTY context: without it claude waits for interactive permission
// prompts and buffers all stream-json output until the task ends.
func (claudeHarness) Launch(req Request) (Command, error) {
	argv := []string{"--dangerously-skip-permissions", "-p", req.Prompt}
	var input io.Reader
	if req.Permission <= PermissionLook {
		tools := ""
		if req.Permission == PermissionLook {
			tools = "Read,Grep,Glob"
		}
		argv, input = []string{"-p", "--tools", tools, "--strict-mcp-config"}, strings.NewReader(req.Prompt)
	}
	argv = append(argv, "--verbose", "--output-format", "stream-json")
	if req.Model != "" {
		argv = append(argv, "--model", req.Model)
	}
	if req.SessionID != "" {
		argv = append(argv, "--resume", req.SessionID)
	}
	files := "Write,Edit,MultiEdit,NotebookEdit"
	if req.SessionID != "" && req.Fork {
		argv, files = append(argv, "--fork-session"), "Edit(//**),Bash(**)"
	}
	var without []string
	if req.Permission == PermissionReadOnly {
		without = append(without, files)
	}
	if req.NoHelpers {
		without = append(without, "Agent,Task,Workflow")
	}
	if len(without) > 0 {
		argv = append(argv, "--disallowedTools", strings.Join(without, ","))
	}
	if req.Permission > PermissionLook { // nobody reads how a title was found
		argv = append(argv, "--settings", `{"showThinkingSummaries":true}`)
	}
	return Command{Args: argv, Input: input}, nil
}

// claudeLine is one line of the output. Every line names the session. The line that ends a run
// has the type "result" or none.
type claudeLine struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`
	Model     string `json:"model"`            // of the run, on its first line
	Estimated int    `json:"estimated_tokens"` // of a thought that is not over
	// Parent is the use of a tool that started the helper which the line is of.
	Parent string `json:"parent_tool_use_id"`
	// Answer is what a tool has answered, in a form of the tool's own.
	Answer jsontext.Value `json:"tool_use_result"`
	// ToolUseID, Status and Summary tell how something ended that went on in the background.
	ToolUseID string `json:"tool_use_id"`
	Status    string `json:"status"`
	Summary   string `json:"summary"`
	Message   *struct {
		ID      string         `json:"id"`    // the same on the lines with the parts of one message
		Model   string         `json:"model"` // that wrote the message, which may be the one of a helper
		Content jsontext.Value `json:"content"`
		Usage   *claudeUsage   `json:"usage"`
	} `json:"message"`

	Result       string       `json:"result"`
	Errors       []string     `json:"errors"` // in place of a result when the run failed
	ThreadID     string       `json:"thread_id"`
	StopReason   string       `json:"stop_reason"`
	IsError      bool         `json:"is_error"`
	TotalCostUSD float64      `json:"total_cost_usd"` // of the whole session, when the run went on with one
	Usage        *claudeUsage `json:"usage,omitzero"`
	// SinceLast is what this run has used, by model and with its helpers. Older programs do not
	// tell it.
	SinceLast map[string]claudeModelUsage `json:"model_usage_since_last_result"`
}

type claudeModelUsage struct {
	InputTokens              int     `json:"inputTokens"`
	OutputTokens             int     `json:"outputTokens"`
	ThinkingTokens           int     `json:"thinkingTokens"`
	CacheReadInputTokens     int     `json:"cacheReadInputTokens"`
	CacheCreationInputTokens int     `json:"cacheCreationInputTokens"`
	CostUSD                  float64 `json:"costUSD"`
}

// claudeBlock is a part of a message.
type claudeBlock struct {
	Type      string         `json:"type"`
	Text      string         `json:"text"`
	Thinking  string         `json:"thinking"`
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Input     jsontext.Value `json:"input"`
	ToolUseID string         `json:"tool_use_id"`
	IsError   bool           `json:"is_error"`
	Content   jsontext.Value `json:"content"` // of the answer of a tool
}

type claudeUsage struct {
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	Details                  struct {
		ThinkingTokens int `json:"thinking_tokens"`
	} `json:"output_tokens_details"`
}

func (u claudeUsage) usage() Usage {
	return Usage{
		InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, ThinkingTokens: u.Details.ThinkingTokens,
		CacheReadTokens: u.CacheReadInputTokens, CacheCreationTokens: u.CacheCreationInputTokens,
	}
}

// noModel is what Claude Code names as the model of a message that it has written itself, such
// as one about a sign-in that does not hold.
const noModel = "<synthetic>"

// Events implements [Harness].
func (claudeHarness) Events(raw []byte) []Event {
	var line claudeLine
	if json.Unmarshal(raw, &line, jsonopt.Read) != nil {
		return nil
	}
	about := Event{SessionID: line.SessionID}
	switch line.Type {
	case "system":
		switch line.Subtype {
		case "init":
			about.Kind, about.Model = KindSystemInit, line.Model
		case "thinking_tokens":
			about.Kind, about.Tokens = KindThinking, line.Estimated
		case "task_notification":
			about.Kind, about.Tool = KindToolCallEnd, line.ended()
		case "compact_boundary":
			about.shortened = true
		}
		return []Event{about}
	case "assistant", "user":
		if line.Message == nil || line.goesOn() {
			return []Event{about}
		}
		about.Helper = line.Parent
		if line.Message.Model != noModel {
			about.Model = line.Message.Model
		}
		events := claudeMessage(about, line.Message.Content)
		if used := line.Message.Usage; used != nil {
			events = append(events, Event{Usage: new(used.usage()), request: line.Message.ID})
		}
		return events
	case "", "result":
		return []Event{claudeResult(line)}
	default:
		// Another kind of line, such as rate_limit_event, must not pass for a result.
		return []Event{about}
	}
}

// goesOn reports whether the answer of a tool says only that a helper has started. The helper
// works in the background, and a line of its own tells when it has ended.
func (line claudeLine) goesOn() bool {
	var answer struct {
		Status string `json:"status"`
	}
	return json.Unmarshal(line.Answer, &answer, jsonopt.Read) == nil && answer.Status == "async_launched"
}

// ended returns the end of a tool that went on in the background.
func (line claudeLine) ended() *ToolCall {
	call := &ToolCall{ID: line.ToolUseID}
	if line.Status == "failed" {
		call.Error = cmp.Or(line.Summary, "failed")
	} else {
		call.Output = answered(line.Summary)
	}
	return call
}

// claudeMessage returns an event for each part of a message. Without any, it returns what is
// known about the message.
func claudeMessage(about Event, content jsontext.Value) []Event {
	var events []Event
	for _, block := range claudeBlocks(content) {
		e := about
		switch block.Type {
		case "text":
			e.Kind, e.Text = KindAssistantText, block.Text
		case "thinking":
			e.Kind, e.Text = KindThinking, block.Thinking
		case "tool_use":
			e.Kind, e.Tool = KindToolCallStart, &ToolCall{ID: block.ID, Name: block.Name, Input: block.Input}
		case "tool_result":
			e.Kind, e.Tool = KindToolCallEnd, &ToolCall{ID: block.ToolUseID}
			if block.IsError {
				e.Tool.Error = cmp.Or(claudeText(block.Content), "failed")
			} else {
				e.Tool.Output = answered(claudeText(block.Content))
			}
		default:
			continue
		}
		events = append(events, e)
	}
	if len(events) == 0 {
		return []Event{about}
	}
	return events
}

// claudeBlocks returns the parts of a message. What a person wrote may be only a text, which is
// no event.
func claudeBlocks(content jsontext.Value) []claudeBlock {
	var blocks []claudeBlock
	if json.Unmarshal(content, &blocks, jsonopt.Read) == nil {
		return blocks
	}
	var one claudeBlock
	if json.Unmarshal(content, &one, jsonopt.Read) == nil {
		return []claudeBlock{one}
	}
	return nil
}

// claudeText returns the answer of a tool, which is a text or a list of them.
func claudeText(content jsontext.Value) string {
	var text string
	if json.Unmarshal(content, &text, jsonopt.Read) == nil {
		return text
	}
	var all strings.Builder
	for _, block := range claudeBlocks(content) {
		all.WriteString(block.Text)
	}
	return all.String()
}

// claudeResult reads the line that ends a run. A run that waits for an answer ends with
// an empty result, so the line is known by its fields and not by the result.
func claudeResult(line claudeLine) Event {
	e := Event{SessionID: cmp.Or(line.SessionID, line.ThreadID)}
	if line.Type != "result" && e.SessionID == "" && line.StopReason == "" &&
		line.Result == "" && !line.IsError && line.Usage == nil {
		return e
	}
	e.Kind = KindResult
	if line.IsError {
		e.Kind = KindError
	}
	e.StopReason, e.Subtype = line.StopReason, line.Subtype
	e.Text = cmp.Or(line.Result, strings.Join(line.Errors, "\n"))
	e.Usage, e.sinceLast = line.used(), line.SinceLast != nil
	return e
}

// used returns what the run has used, or nil when the line does not tell.
func (line claudeLine) used() *Usage {
	if line.SinceLast != nil {
		var all Usage
		for _, u := range line.SinceLast {
			all = all.plus(Usage{
				InputTokens: u.InputTokens, OutputTokens: u.OutputTokens, ThinkingTokens: u.ThinkingTokens,
				CacheReadTokens: u.CacheReadInputTokens, CacheCreationTokens: u.CacheCreationInputTokens, CostUSD: u.CostUSD,
			})
		}
		return &all
	}
	if line.Usage == nil && line.TotalCostUSD == 0 {
		return nil
	}
	used := Usage{CostUSD: line.TotalCostUSD}
	if line.Usage != nil {
		used = used.plus(line.Usage.usage())
	}
	return &used
}

// Program implements [Harness].
func (claudeHarness) Program() Program {
	return Program{
		Name: "Claude Code", Command: "claude", Setting: "WALLFACER_HOST_CLAUDE_BINARY",
		Install: "npm i -g @anthropic-ai/claude-code",
	}
}

// Can implements [Harness]: --tools "" leaves no tool, and --strict-mcp-config no server of
// tools.
func (claudeHarness) Can() Abilities {
	return Abilities{Resume: true, Fork: true, Toolless: true, Works: true}
}
