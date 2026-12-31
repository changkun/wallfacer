// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"fmt"
	"strings"
	"time"
)

// A TaskNews is what became of a task that comes from a chat. The agent of the chat has a turn
// about it that nobody has asked for.
//
//ts:export ChatNews
type TaskNews struct {
	Task  string    `json:"task"`
	Title string    `json:"title"`
	State NewsState `json:"state"`
}

// NewsState is how a task stands that goes no further by itself.
//
//ts:export ChatNewsState
type NewsState string

// The states of a task that are news.
const (
	NewsWaits  NewsState = "waits"  // for the person
	NewsFailed NewsState = "failed" // and is not tried again
	NewsLanded NewsState = "landed"
)

// Heard is how far the agent of a chat knows what became of its tasks.
type Heard struct {
	// Tasks has by their ID how those stood that went no further when the last turn began.
	Tasks map[string]string `json:"tasks"`
	// Alone is how many turns in a row were about news, since the person wrote last.
	Alone int `json:"alone,omitzero"`
}

var newsInWords = map[NewsState]string{
	NewsWaits:  "waits for the person",
	NewsFailed: "has failed",
	NewsLanded: "has landed",
}

// NoteOfNews is what a chat shows above the answer to news.
func NoteOfNews(news []TaskNews) Message {
	said := make([]string, 0, len(news))
	for _, n := range news {
		said = append(said, fmt.Sprintf("“%s” %s.", n.Title, newsInWords[n.State]))
	}
	return Message{Role: "system", Content: strings.Join(said, " "), Timestamp: time.Now().UTC(), News: news}
}
