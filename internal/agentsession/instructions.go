// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"strings"
)

// An Instruction is something that the agent of a chat has to know as long as the chat goes on.
type Instruction struct {
	About string // tells it from the others of the chat; one with the same name replaces it
	Text  string // empty when there is nothing to know
}

// Instructions are those of a chat, in the order in which they are told.
//
// An agent is told each of them once. It still has them when it goes on with its session, and
// what it is told again it pays for again, with this message and with every one that follows.
type Instructions []Instruction

// Told says for each instruction that a session was told, by its name, in which words.
type Told map[string]string

// Without leaves out what a session was told already, in the same words.
func (all Instructions) Without(told Told) Instructions {
	var left Instructions
	for _, i := range all {
		if i.Text != "" && told[i.About] != i.words() {
			left = append(left, i)
		}
	}
	return left
}

// After returns what a session was told once it has these, too.
func (all Instructions) After(told Told) Told {
	now := Told{}
	maps.Copy(now, told)
	for _, i := range all {
		if i.Text != "" {
			now[i.About] = i.words()
		}
	}
	return now
}

// Before puts the instructions in front of a text.
func (all Instructions) Before(text string) string {
	if before := all.String(); before != "" {
		return before + "\n\n" + text
	}
	return text
}

// String returns the instructions as an agent is told them.
func (all Instructions) String() string {
	var parts []string
	for _, i := range all {
		if i.Text != "" {
			parts = append(parts, strings.TrimSpace(i.Text))
		}
	}
	return strings.Join(parts, "\n\n")
}

// words stands for the text in what is stored with a chat.
func (i Instruction) words() string {
	sum := sha256.Sum256([]byte(i.Text))
	return hex.EncodeToString(sum[:8])
}
