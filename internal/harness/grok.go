// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package harness

import (
	"encoding/json/jsontext"
	"encoding/json/v2"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

func init() {
	Register(&grokHarness{})
}

// grokHarness adapts the `grok` CLI of Grok Build to the canonical Harness contract. Until
// December 2026 its place had the CLI of Cursor, which has become a part of it, see
// [cursorEvent].
type grokHarness struct{}

// ID returns harness.Grok.
func (grokHarness) ID() ID { return Grok }

// Launch returns the arguments of grok for a request:
//
//	grok --output-format streaming-messages-json --no-auto-update --no-plan
//	     [--cwd <cwd>] [--model <m>] [--resume <sid> [--fork-session]] [--no-subagents]
//	     --always-approve [--deny Edit --deny Write [--deny Bash]]  (the denials for Permission ReadOnly)
//	     --tools read_file,grep,list_dir --deny MCPTool             (Permission Look | None)
//	     --prompt-file <path>
//
// The prompt is always in a file: grok reads none from its input, and an argument that begins
// with a dash would pass for a flag. Nobody is there to accept a plan or to answer whether a
// tool may run, so there is no planning, and without --always-approve only the tools run that
// read. A denial stands above that flag. In a copy of a session no command runs either, because
// that would be in the folder of the task.
//
// An empty list of tools means all of them, so an agent without any still has those that read.
// The sandbox of grok is not used: it keeps an agent from the git folder of a worktree, and a
// session refuses to go on under another profile than the one it was made with.
func (grokHarness) Launch(req Request) (Command, error) {
	argv := []string{"--output-format", "streaming-messages-json", "--no-auto-update", "--no-plan"}
	if req.Cwd != "" {
		argv = append(argv, "--cwd", req.Cwd)
	}
	if req.Model != "" {
		argv = append(argv, "--model", req.Model)
	}
	fork := req.SessionID != "" && req.Fork
	if req.SessionID != "" {
		argv = append(argv, "--resume", req.SessionID)
	}
	if fork {
		argv = append(argv, "--fork-session")
	}
	if req.NoHelpers {
		argv = append(argv, "--no-subagents")
	}
	if req.Permission <= PermissionLook {
		argv = append(argv, "--tools", "read_file,grep,list_dir", "--deny", "MCPTool")
	} else {
		argv = append(argv, "--always-approve")
	}
	if req.Permission == PermissionReadOnly {
		argv = append(argv, "--deny", "Edit", "--deny", "Write")
		if fork {
			argv = append(argv, "--deny", "Bash")
		}
	}
	return Command{Args: append(argv, "--prompt-file"), File: req.orGoOn()}, nil
}

// Events implements [Harness]. The lines have the form of those of Claude Code. The last one
// tells what the prompt has used and not the whole session, with zeros where grok does not
// know it.
func (grokHarness) Events(raw []byte) []Event {
	if e, ok := cursorEvent(raw); ok {
		return []Event{e}
	}
	events := claudeHarness{}.Events(raw)
	for i, e := range events {
		switch {
		case e.Kind == KindToolCallStart:
			e.Tool.Input = grokInput(e.Tool.Input)
		case (e.Kind == KindResult || e.Kind == KindError) && e.Usage != nil:
			events[i].sinceLast = true
			if *e.Usage == (Usage{}) {
				events[i].Usage = nil
			}
		}
	}
	return events
}

// grokInput gives the path among the input of a tool the name that it has with the others.
func grokInput(input jsontext.Value) jsontext.Value {
	var fields map[string]jsontext.Value
	if json.Unmarshal(input, &fields, jsonopt.Read) != nil {
		return input
	}
	renamed := false
	for was, is := range map[string]string{"target_file": "file_path", "target_directory": "path"} {
		if path, ok := fields[was]; ok {
			delete(fields, was)
			fields[is], renamed = path, true
		}
	}
	if !renamed {
		return input
	}
	raw, err := json.Marshal(fields, jsonopt.Write)
	if err != nil {
		return input // it was JSON, so it can be written
	}
	return raw
}

// Program implements [Harness].
func (grokHarness) Program() Program {
	return Program{
		Name: "Grok Build", Command: "grok", Setting: "WALLFACER_HOST_GROK_BINARY",
		Page: "https://docs.grok.com/build/overview",
	}
}

// Can implements [Harness].
func (grokHarness) Can() Abilities { return Abilities{Resume: true, Fork: true, Works: true} }
