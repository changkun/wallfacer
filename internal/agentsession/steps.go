// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"path"
	"path/filepath"
	"regexp"
	"slices"

	"latere.ai/x/wallfacer/internal/harness"
)

// steps are what an agent has done, as far as it names files.
type steps struct {
	wrote []string // the files that a tool wrote, as the agent has named them
	ran   []string // the commands
}

// stepsIn returns the steps that events tell of, see [harness.ReadEvents].
func stepsIn(events []byte) steps {
	var did steps
	for e := range harness.ReadEvents(events) {
		if e.Tool == nil {
			continue
		}
		did.wrote = append(did.wrote, e.Tool.Wrote()...)
		if command := e.Tool.Command(); command != "" {
			did.ran = append(did.ran, command)
		}
	}
	return did
}

func (s steps) and(more steps) steps {
	return steps{wrote: append(s.wrote, more.wrote...), ran: append(s.ran, more.ran...)}
}

// named are the files that the steps of a turn name until now.
type named struct {
	wrote map[string]bool // by their paths, see resolved
	ran   []string
}

func (t *Turn) named() named {
	t.runtime.mu.Lock()
	did := steps{wrote: slices.Clone(t.steps.wrote), ran: slices.Clone(t.steps.ran)}
	t.runtime.mu.Unlock()
	files := map[string]bool{}
	for _, file := range did.wrote {
		if !filepath.IsAbs(file) {
			file = filepath.Join(t.runtime.hostWorkDir(), file)
		}
		files[resolved(file)] = true
	}
	return named{wrote: files, ran: did.ran}
}

// runs reports whether a command names a file. It can do so from another folder, so the last
// part of the path is enough, except for a README, which many folders have.
func (n named) runs(file string) bool {
	if len(n.ran) == 0 {
		return false
	}
	name := path.Base(file)
	if name == "README.md" {
		name = file
	}
	return slices.ContainsFunc(n.ran, regexp.MustCompile(`(?:^|[^\w.-])`+regexp.QuoteMeta(name)+`(?:$|[^\w.-])`).MatchString)
}

// resolved returns the path of a file without the links on the way to it. An agent can name a
// folder by where a link leads, and the file can be gone.
func resolved(file string) string {
	if at, err := filepath.EvalSymlinks(file); err == nil {
		return at
	}
	parent := filepath.Dir(file)
	if parent == file {
		return file
	}
	return filepath.Join(resolved(parent), filepath.Base(file))
}
