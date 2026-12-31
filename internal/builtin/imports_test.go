// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package builtin_test

import (
	"os/exec"
	"strings"
	"testing"
)

// The libraries of the two agents, the one that works here and the one at latere.ai, are known in this
// package and nowhere else. The server starts it as it starts any other program, and knows only the
// events that it prints.
func TestOnlyThisPackageKnowsTheAgents(t *testing.T) {
	t.Parallel()
	const imports = "{{.ImportPath}}{{range .Imports}} {{.}}{{end}}{{range .TestImports}} {{.}}{{end}}{{range .XTestImports}} {{.}}{{end}}"
	out, err := exec.CommandContext(t.Context(), "go", "list", "-e", "-f", imports, "latere.ai/x/wallfacer/...").Output()
	if err != nil {
		t.Fatalf("list the packages: %v", err)
	}
	here := map[string]int{"latere.ai/x/topos/": 0, "latere.ai/x/sdk-go/": 0}
	for line := range strings.Lines(string(out)) {
		path, imported, _ := strings.Cut(strings.TrimSpace(line), " ")
		for i := range strings.FieldsSeq(imported) {
			for library := range here {
				switch {
				case !strings.HasPrefix(i+"/", library):
				case path == "latere.ai/x/wallfacer/internal/builtin":
					here[library]++
				default:
					t.Errorf("%s imports %s", path, i)
				}
			}
		}
	}
	for library, times := range here {
		if times == 0 {
			t.Errorf("no import of %s was seen in this package, so the test sees none at all", library)
		}
	}
}
