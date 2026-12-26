// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package graphtest has a model for the tests of agents that run in this
// process, so that they need neither a credential nor a network.
package graphtest

import (
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// ServeModel starts a model gateway and returns its address. Its model first
// has the shell echo the prompt, so that a prompt like "text > file" leaves a
// file in the folder of the run, and says in the next turn that it is done.
func ServeModel(t testing.TB) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(answer))
	t.Cleanup(srv.Close)
	return srv.URL
}

type message struct {
	Role   string `json:"role"`
	Blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"blocks"`
}

func (m message) has(blockType string) bool {
	for _, b := range m.Blocks {
		if b.Type == blockType {
			return true
		}
	}
	return false
}

func answer(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Messages []message `json:"messages"`
	}
	if err := json.UnmarshalRead(r.Body, &req, jsonopt.Read); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	frame := func(kind, data string) { _, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, data) }
	// value puts v into the data of a frame.
	value := func(v any) string {
		data, err := json.Marshal(v, jsonopt.Write)
		if err != nil {
			panic(err) // a string or a map of strings
		}
		return string(data)
	}
	say := func(text string) {
		frame("block_start", `{"type":"block_start","index":0,"block":{"type":"text"}}`)
		frame("text_delta", `{"type":"text_delta","index":0,"delta":`+value(text)+`}`)
		frame("block_stop", `{"type":"block_stop","index":0}`)
	}

	frame("message_start", `{"type":"message_start","id":"msg","model":"test"}`)
	ran := slices.ContainsFunc(req.Messages, func(m message) bool { return m.has("tool_result") })
	prompt := slices.IndexFunc(req.Messages, func(m message) bool { return m.Role == "user" && m.has("text") })
	if ran || prompt < 0 {
		say("The command ran.")
		frame("message_delta", `{"type":"message_delta","stop_reason":"end_turn","usage":{"input_tokens":20,"output_tokens":3}}`)
	} else {
		say("I run the prompt.")
		command := value(map[string]string{"command": "echo " + req.Messages[prompt].Blocks[0].Text})
		frame("block_start", `{"type":"block_start","index":1,"block":{"type":"tool_use","tool_use":{"id":"call-1","name":"bash"}}}`)
		frame("args_delta", `{"type":"args_delta","index":1,"delta":`+value(command)+`}`)
		frame("block_stop", `{"type":"block_stop","index":1}`)
		frame("message_delta", `{"type":"message_delta","stop_reason":"tool_use","usage":{"input_tokens":10,"output_tokens":5}}`)
	}
	frame("message_stop", `{"type":"message_stop"}`)
}
