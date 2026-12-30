// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin_test

import (
	"os/exec"
	"strings"
	"testing"
)

// The library of the agent is known here and nowhere else. The server starts the agent as it starts
// any other program, and knows only the events that this package prints.
func TestOnlyThisPackageKnowsTopos(t *testing.T) {
	t.Parallel()
	const imports = "{{.ImportPath}}{{range .Imports}} {{.}}{{end}}{{range .TestImports}} {{.}}{{end}}{{range .XTestImports}} {{.}}{{end}}"
	out, err := exec.CommandContext(t.Context(), "go", "list", "-e", "-f", imports, "latere.ai/x/wallfacer/...").Output()
	if err != nil {
		t.Fatalf("list the packages: %v", err)
	}
	here := 0
	for line := range strings.Lines(string(out)) {
		path, imported, _ := strings.Cut(strings.TrimSpace(line), " ")
		for _, i := range strings.Fields(imported) {
			switch {
			case !strings.HasPrefix(i+"/", "latere.ai/x/topos/"):
			case path == "latere.ai/x/wallfacer/internal/builtin":
				here++
			default:
				t.Errorf("%s imports %s", path, i)
			}
		}
	}
	if here == 0 {
		t.Error("no import of this package was seen, so the test sees none at all")
	}
}
