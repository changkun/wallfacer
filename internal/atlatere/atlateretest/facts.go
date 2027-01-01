// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package atlateretest

import (
	"fmt"
	"strings"
)

// Folders is the first thing that a person is told before a computer is connected.
const Folders = "Sessions you start in Latere will run commands and read and edit files on this computer, in these folders only:"

// factsOf returns what a person is told, word for word as the latere command 0.47 does for a
// connection that it proposes.
func factsOf(terms policy) []map[string]any {
	var folders []string
	for _, f := range terms.Folders {
		folders = append(folders, fmt.Sprintf("%s (read-write)", f.Path))
	}
	return []map[string]any{
		{"kind": "folders", "text": Folders, "items": folders},
		{"kind": "secrets", "text": "Everything in these folders is readable to the agent, a project's .env file and other secrets kept there included."},
		{
			"kind": "network", "text": "Network: commands may reach these hosts only:", "items": []string{"github.com", "proxy.golang.org"},
			"note": "A host that accepts writes, such as a git host, can carry data out.",
		},
		{"kind": "who", "text": strings.Join([]string{
			"Only sessions you start, and triggers you own, can use this computer.",
			"Sessions you start, and your triggers that run on a schedule, start on this computer without asking here.",
			"A trigger that runs on mail or a webhook asks here first, since anyone with its address can send it input.",
			"Each command that changes something is still approved in the chat, unless you approved a matching one before.",
			"Anyone who can start sessions as you can reach these folders, still confined to them: never your credentials, keychains or browser profiles, and no network beyond what is listed above.",
			"To be asked here before every session starts, run `latere devices policy --session-start ask`.",
		}, " ")},
		{"kind": "log", "text": strings.Join([]string{
			"What the agent reads on this computer goes to the session's log and to the model.",
			"In an organization's conversation, that organization can read it too.",
		}, " ")},
	}
}
