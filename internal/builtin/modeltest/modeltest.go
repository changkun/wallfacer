// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package modeltest stands in for the address where the models of an account are asked, so
// that a test of the agent of Wallfacer needs neither a key nor a network.
package modeltest

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Runs begins an answer that has the agent run a command, which is the rest of it, and Leaves one
// that does not wait for the command. Uses begins one with another tool: its name, a space and
// what it is given, as JSON. Every other answer is a text. Thinks begins a line before the answer
// that is a thought.
const (
	Runs   = "$ "
	Leaves = "& "
	Uses   = "@ "
	Thinks = "~ "
)

// Provider is the address. It answers in the forms of Anthropic and OpenAI. Its fields are set
// before the first request.
type Provider struct {
	URL string
	// Many says that it has the models of several makers, as the address of Latere does.
	Many bool
	// Refuses is the status with which it answers in place of a model, and Reason the name of
	// the error.
	Refuses int
	Reason  string
	// Reads is how many tokens each request is said to have, or 0 for the usual few.
	Reads int64
	// Stops is why an answer has ended, when the model was not done with it.
	Stops string
	// Answer returns the answer to a request, in the place of those of Serve.
	Answer func(Request) string

	mu      sync.Mutex
	answers []string
	asked   []Request
}

// Request is what a model was asked.
type Request struct {
	Path string
	Key  string
	Body map[string]any
}

// Text returns the whole request as it was sent, for a test that looks for some words.
func (r Request) Text() string {
	raw, err := json.Marshal(r.Body, jsonopt.Write, json.Deterministic(true))
	if err != nil {
		panic(err) // it was read from JSON
	}
	return string(raw)
}

// Prompt returns the last thing that a person has said, of a request in the form of Anthropic,
// and whether the agent has used a tool since.
func (r Request) Prompt() (text string, used bool) {
	var body struct {
		Messages []struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(r.Text()), &body, jsonopt.Read); err != nil {
		panic(err)
	}
	for _, m := range body.Messages {
		for _, block := range m.Content {
			switch {
			case block.Type == "tool_result":
				used = true
			case block.Type == "text" && m.Role == "user":
				text, used = block.Text, false
			}
		}
	}
	return text, used
}

// Result returns what the last tool has said, of a request in the form of Anthropic.
func (r Request) Result() (text string) {
	var body struct {
		Messages []struct {
			Content []struct {
				Type    string `json:"type"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(r.Text()), &body, jsonopt.Read); err != nil {
		panic(err)
	}
	for _, m := range body.Messages {
		for _, block := range m.Content {
			if block.Type == "tool_result" && len(block.Content) > 0 {
				text = block.Content[0].Text
			}
		}
	}
	return text
}

// Echo is an answer for a [Provider] that has the shell echo the prompt, so that a prompt such
// as "text > file" leaves a file, and then says that it is done.
func Echo(r Request) string {
	text, used := r.Prompt()
	if used {
		return "The command ran."
	}
	return Runs + "echo " + text
}

// Serve starts a provider that gives the answers in their order, and "Done." after them.
func Serve(t testing.TB, answers ...string) *Provider {
	t.Helper()
	p := &Provider{answers: answers}
	server := httptest.NewServer(p)
	t.Cleanup(server.Close)
	p.URL = server.URL
	return p
}

// Asked returns the requests to a model so far.
func (p *Provider) Asked() []Request {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]Request(nil), p.asked...)
}

// Offers are the models of a provider that has many.
const Offers = `{"data":[
	{"id":"openai/gpt-6-sol"},{"id":"anthropic/claude-opus-5"},{"id":"anthropic/claude-haiku-5.5"},
	{"id":"anthropic/claude-opus-5.6","context_window":500000,"max_output_tokens":9000}
]}`

// ServeHTTP implements [http.Handler].
func (p *Provider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case strings.HasSuffix(r.URL.Path, "/.well-known/lux") && p.Many:
		_, _ = fmt.Fprintf(w, `{"name":"lux","doors":{"openai":"%[1]s/openai","anthropic":"%[1]s/anthropic"}}`, p.URL)
		return
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/models") && p.Many:
		_, _ = io.WriteString(w, Offers)
		return
	case r.Method == http.MethodGet:
		http.NotFound(w, r)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	req := Request{Path: r.URL.Path, Key: r.Header.Get("X-Api-Key") + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")}
	if err := json.UnmarshalRead(r.Body, &req.Body, jsonopt.Read); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	p.asked = append(p.asked, req)
	if p.Refuses != 0 {
		w.WriteHeader(p.Refuses)
		_, _ = fmt.Fprintf(w, `{"type":"error","error":{"type":%q,"message":"No."}}`, p.Reason)
		return
	}
	next := "Done."
	switch {
	case p.Answer != nil:
		next = p.Answer(req)
	case len(p.answers) > 0:
		next, p.answers = p.answers[0], p.answers[1:]
	}
	w.Header().Set("Content-Type", "text/event-stream")
	if strings.HasSuffix(r.URL.Path, "/responses") {
		p.asOpenAI(w, next)
	} else {
		p.asAnthropic(w, next)
	}
}

// quoted returns a value as JSON, for the line of a stream.
func quoted(v any) string {
	raw, err := json.Marshal(v, jsonopt.Write)
	if err != nil {
		panic(err) // a string or the arguments of a tool
	}
	return string(raw)
}

// toolOf returns the tool that an answer uses, and what it is given.
func toolOf(answer string) (tool, input string) {
	if command, ok := strings.CutPrefix(answer, Runs); ok {
		return "bash", quoted(map[string]any{"command": command})
	}
	if command, ok := strings.CutPrefix(answer, Leaves); ok {
		return "bash", quoted(map[string]any{"command": command, "background": true})
	}
	if use, ok := strings.CutPrefix(answer, Uses); ok {
		tool, input, _ = strings.Cut(use, " ")
	}
	return tool, input
}

func (p *Provider) asAnthropic(w io.Writer, next string) {
	line := func(kind, data string) { _, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data) }
	line("message_start", fmt.Sprintf(`{"type":"message_start","message":{"id":"m","type":"message","role":"assistant","model":"m","content":[],"usage":{"input_tokens":%d,"cache_read_input_tokens":100,"output_tokens":1}}}`, cmp.Or(p.Reads, 10)))
	stop, at := "end_turn", 0
	if rest, ok := strings.CutPrefix(next, Thinks); ok {
		var thought string
		thought, next, _ = strings.Cut(rest, "\n")
		line("content_block_start", `{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}`)
		line("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":%s}}`, quoted(thought)))
		line("content_block_delta", `{"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"s"}}`)
		line("content_block_stop", `{"type":"content_block_stop","index":0}`)
		at = 1
	}
	if tool, input := toolOf(next); tool != "" {
		stop = "tool_use"
		line("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"tool_use","id":"toolu_%d","name":%q,"input":{}}}`, at, len(p.asked), tool))
		line("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"input_json_delta","partial_json":%s}}`, at, quoted(input)))
	} else {
		line("content_block_start", fmt.Sprintf(`{"type":"content_block_start","index":%d,"content_block":{"type":"text","text":""}}`, at))
		line("content_block_delta", fmt.Sprintf(`{"type":"content_block_delta","index":%d,"delta":{"type":"text_delta","text":%s}}`, at, quoted(next)))
	}
	if p.Stops != "" {
		stop = p.Stops
	}
	line("content_block_stop", fmt.Sprintf(`{"type":"content_block_stop","index":%d}`, at))
	line("message_delta", fmt.Sprintf(`{"type":"message_delta","delta":{"stop_reason":%q},"usage":{"output_tokens":5}}`, stop))
	line("message_stop", `{"type":"message_stop"}`)
}

func (p *Provider) asOpenAI(w io.Writer, next string) {
	line := func(kind, data string) { _, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data) }
	item := fmt.Sprintf(`{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":%s,"annotations":[]}]}`, quoted(next))
	line("response.created", `{"type":"response.created","sequence_number":0,"response":{"id":"r","object":"response","status":"in_progress","model":"m","output":[]}}`)
	line("response.output_item.added", `{"type":"response.output_item.added","sequence_number":1,"output_index":0,"item":{"type":"message","id":"msg_1","role":"assistant","status":"in_progress","content":[]}}`)
	line("response.content_part.added", `{"type":"response.content_part.added","sequence_number":2,"item_id":"msg_1","output_index":0,"content_index":0,"part":{"type":"output_text","text":"","annotations":[]}}`)
	line("response.output_text.delta", fmt.Sprintf(`{"type":"response.output_text.delta","sequence_number":3,"item_id":"msg_1","output_index":0,"content_index":0,"delta":%s}`, quoted(next)))
	line("response.output_item.done", `{"type":"response.output_item.done","sequence_number":4,"output_index":0,"item":`+item+`}`)
	line("response.completed", `{"type":"response.completed","sequence_number":5,"response":{"id":"r","object":"response","status":"completed","model":"m","output":[`+item+`],"usage":{"input_tokens":10,"output_tokens":5,"total_tokens":15}}}`)
}
