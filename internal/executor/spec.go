// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package executor

// Spec describes the launch of a host process: the
// agent binary is selected by Env["WALLFACER_AGENT"], invoked with Cmd, in
// WorkDir, with Env (and EnvFile) merged into its environment. Labels carry
// task metadata surfaced by List().
type Spec struct {
	Name    string            // process / handle name
	Labels  map[string]string // task metadata (e.g. wallfacer.task.id)
	EnvFile string            // env file merged into the child environment
	Env     map[string]string // env vars overlaid on top (wins on collision)
	WorkDir string            // child process working directory (host path)
	Cmd     []string          // agent argv (after harness BuildArgv)

	// Writable are folders beside WorkDir that the agent has to write into.
	Writable []string
	// AnswerOnly gives the agent no tool, see PermissionNone in internal/harness.
	AnswerOnly bool
}
