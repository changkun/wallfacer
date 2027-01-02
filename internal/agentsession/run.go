// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"strings"

	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/place"
)

// runOf returns the run of an agent that works in the first folder of the workspace.
func (p *Runtime) runOf(sb harness.ID, asked harness.Request) place.Run {
	asked.Cwd = p.firstFolder()
	return place.Run{Harness: sb, Request: asked, Name: "wallfacer-agent-" + truncFingerprint(p.fingerprint), Task: agentSessionTaskID}
}

// firstFolder returns the folder that the agent works in. Without any it is
// empty, and the agent works in that of the server.
func (p *Runtime) firstFolder() string {
	if p.folders == nil {
		return ""
	}
	for _, ws := range p.folders() {
		if ws = strings.TrimSpace(ws); ws != "" {
			return ws
		}
	}
	return ""
}
