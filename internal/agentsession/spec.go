// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"strings"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
)

// buildSpec describes the process of an agent that works in the first folder of the
// workspace.
func (p *Runtime) buildSpec(name string, sb harness.ID, asked harness.Request) executor.Spec {
	asked.Cwd = p.hostWorkDir()
	return executor.Spec{
		Harness: sb, Request: asked, Name: name, EnvFile: p.envFile,
		Labels: map[string]string{
			"wallfacer.task.id":       agentSessionTaskID,
			"wallfacer.task.activity": "agent-session",
		},
	}
}

// hostWorkDir returns the first folder of the workspace as an absolute host
// path, used as the runtime process's CWD. Empty when there is none (the host
// backend then inherits its own CWD).
func (p *Runtime) hostWorkDir() string {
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
