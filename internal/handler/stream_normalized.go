// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"io"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// normalizedEvent is the wire shape served by GET /api/tasks/{id}/logs?format=normalized.
// It is a stable projection of harness.Event so the frontend can render a
// trajectory uniformly across every harness without knowing each native
// dialect. Kind is a string token (harness.EventKind.String()) so the wire
// never depends on the enum's int ordering.
type normalizedEvent struct {
	Kind       string           `json:"kind"`
	Text       string           `json:"text,omitempty"`
	Subtype    string           `json:"subtype,omitempty"`
	Tool       *normalizedTool  `json:"tool,omitzero"`
	Usage      *normalizedUsage `json:"usage,omitzero"`
	StopReason string           `json:"stop_reason,omitempty"`
	SessionID  string           `json:"session_id,omitempty"`
}

type normalizedTool struct {
	// ID pairs a tool_start with its tool_end so the renderer collapses them
	// into one row (harnesses that emit only one of the two still render).
	ID     string         `json:"id,omitempty"`
	Name   string         `json:"name,omitempty"`
	Input  jsontext.Value `json:"input,omitzero"`
	Output jsontext.Value `json:"output,omitzero"`
	Error  string         `json:"error,omitempty"`
}

type normalizedUsage struct {
	InputTokens         int     `json:"input_tokens,omitzero"`
	OutputTokens        int     `json:"output_tokens,omitzero"`
	CacheReadTokens     int     `json:"cache_read_tokens,omitzero"`
	CacheCreationTokens int     `json:"cache_creation_tokens,omitzero"`
	CostUSD             float64 `json:"cost_usd,omitzero"`
}

// toNormalized projects a parsed harness.Event onto the wire DTO.
func toNormalized(evt harness.Event) normalizedEvent {
	out := normalizedEvent{
		Kind:       evt.Kind.String(),
		Text:       evt.Text,
		Subtype:    evt.Subtype,
		StopReason: evt.StopReason,
		SessionID:  evt.SessionID,
	}
	if evt.Tool != nil {
		out.Tool = &normalizedTool{
			ID:     evt.Tool.ID,
			Name:   evt.Tool.Name,
			Input:  evt.Tool.Input,
			Output: evt.Tool.Output,
			Error:  evt.Tool.Error,
		}
	}
	if evt.Usage != nil {
		out.Usage = &normalizedUsage{
			InputTokens:         evt.Usage.InputTokens,
			OutputTokens:        evt.Usage.OutputTokens,
			CacheReadTokens:     evt.Usage.CacheReadTokens,
			CacheCreationTokens: evt.Usage.CacheCreationTokens,
			CostUSD:             evt.Usage.CostUSD,
		}
	}
	return out
}

// normalizingWriter turns the output of a harness into one normalizedEvent per
// line. A line may come in pieces; finish sends the last one when it has no end.
// Lines that are no event of the harness, such as warnings, are left out.
type normalizingWriter struct {
	w   io.Writer
	h   harness.Harness
	buf []byte
}

func (nw *normalizingWriter) Write(p []byte) (int, error) {
	nw.buf = append(nw.buf, p...)
	for {
		i := bytes.IndexByte(nw.buf, '\n')
		if i < 0 {
			break
		}
		nw.emit(nw.buf[:i])
		nw.buf = nw.buf[i+1:]
	}
	// Report the caller's bytes as fully consumed; we buffer internally.
	return len(p), nil
}

func (nw *normalizingWriter) emit(line []byte) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return
	}
	evt, err := nw.h.ParseEvent(trimmed)
	if err != nil || evt.Kind == harness.KindUnknown {
		return
	}
	_ = nw.send(toNormalized(evt)) // a client that left ends the request, and with it the relay
}

// send writes one event line to the client.
func (nw *normalizingWriter) send(evt normalizedEvent) error {
	b, err := json.Marshal(evt, jsonopt.Write)
	if err != nil {
		return err
	}
	_, err = nw.w.Write(append(b, '\n'))
	return err
}

// finish flushes any buffered trailing line (a final JSON object with no
// terminating newline). Call once after all writes complete.
func (nw *normalizingWriter) finish() {
	if len(bytes.TrimSpace(nw.buf)) > 0 {
		nw.emit(nw.buf)
		nw.buf = nil
	}
}
