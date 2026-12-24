// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec"
)

// stageSpecs makes a temporary directory the working one and writes files,
// named by their slash-separated path, into it.
func stageSpecs(t *testing.T, files map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		writeSpecFile(t, filepath.Join(dir, filepath.FromSlash(name)), content)
	}
	t.Chdir(dir)
}

var colorCode = regexp.MustCompile("\x1b\\[[0-9;]*m")

// plain drops the color codes from terminal output.
func plain(s string) string {
	return colorCode.ReplaceAllString(s, "")
}

// warnedSpec is a valid spec with one warning: it affects a path that does
// not exist.
func warnedSpec(title string) string {
	return strings.Replace(validSpec(title), "affects: []", "affects: [missing/dir]", 1)
}

func TestCommand_SpecHelp(t *testing.T) {
	for _, flag := range []string{"-h", "-help", "--help"} {
		out := captureStdout(func() { RunSpec("", []string{flag}) })
		if !strings.Contains(out, "wallfacer spec <subcommand>") || !strings.Contains(out, "validate") || !strings.Contains(out, "new") {
			t.Errorf("spec %s = %q, want the usage with both subcommands", flag, out)
		}
	}
}

// TestCommand_SpecValidateReport holds what a run without errors prints: the
// size of the tree, the warnings under the file they are in, and which files
// the arguments narrow the report to.
func TestCommand_SpecValidateReport(t *testing.T) {
	const warning = `warning  affects-exist           affected path "missing/dir" does not exist`
	stageSpecs(t, map[string]string{
		"specs/local/clean.md":  validSpec("Clean"),
		"specs/local/warned.md": warnedSpec("Warned"),
		"tidy/specs/one.md":     validSpec("One"),
	})
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"whole tree", nil, "specs/local/warned.md\n  " + warning + "\n\n0 error(s), 1 warning(s) across 2 specs\n"},
		{"without warnings", []string{"-warnings=false"}, "✓ 2 specs, no issues\n"},
		{"a file with a warning", []string{"specs/local/warned.md"}, "specs/local/warned.md\n  " + warning + "\n\n0 error(s), 1 warning(s)\n"},
		{"a file without", []string{"specs/local/clean.md"}, "✓ no issues\n"},
		{"another root", []string{"-specs-dir", filepath.Join("tidy", "specs")}, "✓ 1 specs, no issues\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := plain(captureStdout(func() { RunSpec("", append([]string{"validate"}, tt.args...)) }))
			if out != tt.want {
				t.Errorf("output = %q\nwant     %q", out, tt.want)
			}
		})
	}
}

func TestCommand_SpecValidateJSON(t *testing.T) {
	stageSpecs(t, map[string]string{
		"specs/local/clean.md":  validSpec("Clean"),
		"specs/local/warned.md": warnedSpec("Warned"),
	})
	out := captureStdout(func() { RunSpec("", []string{"validate", "-json"}) })
	var got struct {
		SpecsDir  string        `json:"specs_dir"`
		SpecCount int           `json:"spec_count"`
		Errors    int           `json:"errors"`
		Warnings  int           `json:"warnings"`
		Results   []spec.Result `json:"results"`
	}
	if err := json.Unmarshal([]byte(out), &got, jsonopt.Read); err != nil {
		t.Fatalf("report is no JSON: %v\n%s", err, out)
	}
	if got.SpecsDir != "specs" || got.SpecCount != 2 || got.Errors != 0 || got.Warnings != 1 {
		t.Errorf("report = %+v, want 2 specs of specs/ with 1 warning", got)
	}
	for _, key := range []string{`"path"`, `"severity"`, `"rule"`, `"message"`} {
		if !strings.Contains(out, key) {
			t.Errorf("report lacks the key %s:\n%s", key, out)
		}
	}
	want := spec.Result{Path: "specs/local/warned.md", Severity: spec.SeverityWarning, Rule: "affects-exist", Message: `affected path "missing/dir" does not exist`}
	if len(got.Results) != 1 || got.Results[0] != want {
		t.Errorf("results = %+v, want %+v", got.Results, want)
	}
}

// TestCommand_SpecValidateProblems holds the report of a tree with errors: a
// file that does not parse is named, files come in path order, and inside a
// file errors come before warnings and then by rule.
func TestCommand_SpecValidateProblems(t *testing.T) {
	stageSpecs(t, map[string]string{
		"specs/local/a.md":        warnedSpec("A"),
		"specs/local/b.md":        strings.NewReplacer("drafted", "nonsense", "effort: small", "effort: vast").Replace(warnedSpec("B")),
		"specs/local/unparsed.md": "---\ntitle: [\n---\n",
	})
	code, out := runCommand(t, ".", nil, "spec", "validate")
	if code != 1 {
		t.Errorf("exit code = %d, want 1", code)
	}
	last := -1
	for _, want := range []string{
		"specs/local/a.md\n  warning  affects-exist ",
		"specs/local/b.md\n  error    valid-effort ", "  error    valid-status ", "  warning  affects-exist ",
		"specs/local/unparsed.md\n  error    parse ",
		"3 error(s), 2 warning(s) across 2 specs\n",
	} {
		at := strings.Index(plain(out)[last+1:], want)
		if at < 0 {
			t.Fatalf("report lacks %q at its place:\n%s", want, plain(out))
		}
		last += 1 + at
	}
}

// TestCommand_SpecValidateFindsTheTree holds that a dependency is looked up in
// the tree that is validated, whatever its directory is called, and that a file
// can be named from the working directory, from the repository or absolutely.
func TestCommand_SpecValidateFindsTheTree(t *testing.T) {
	dependent := strings.Replace(warnedSpec("B"), "depends_on: []", "depends_on: [specs/local/a.md, specs/local/old.md, specs/local/gone.md]", 1)
	files := map[string]string{}
	for _, root := range []string{"other/specs", "other/plans"} {
		files[root+"/local/a.md"] = validSpec("A")
		files[root+"/local/b.md"] = dependent
		files[root+"/.archive/local/old.md"] = validSpec("Old")
	}
	stageSpecs(t, files)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-specs-dir", filepath.Join("other", "specs")},
		{"-specs-dir", filepath.Join("other", "plans")},
		{"-specs-dir", filepath.Join("other", "specs"), filepath.Join("other", "specs", "local", "b.md")},
		{"-specs-dir", filepath.Join("other", "specs"), "specs/local/b.md"},
		{"-specs-dir", filepath.Join(cwd, "other", "specs"), filepath.Join(cwd, "other", "specs", "local", "b.md")},
	} {
		code, out := runCommand(t, ".", nil, append([]string{"spec", "validate"}, args...)...)
		if code != 1 || strings.Count(out, "does not exist") != 2 || !strings.Contains(out, `dependency "specs/local/gone.md" does not exist`) {
			t.Errorf("validate %q: exit code %d; want 1 with one missing dependency and one missing path:\n%s", args, code, plain(out))
		}
	}
	// A file of the tree without findings, by its place in the archive.
	if code, out := runCommand(t, ".", nil, "spec", "validate", "-specs-dir", "other/specs", "specs/.archive/local/old.md"); code != 0 {
		t.Errorf("validate the archived file: exit code %d, want 0:\n%s", code, plain(out))
	}
}

func TestCommand_SpecNewThroughTheHub(t *testing.T) {
	stageSpecs(t, nil)
	out := plain(captureStdout(func() { RunSpec("", []string{"new", "-author", "Tester", "specs/local/fresh.md"}) }))
	if !strings.HasPrefix(out, "✓ created ") || !strings.Contains(filepath.ToSlash(out), "specs/local/fresh.md") {
		t.Errorf("output = %q, want the created path", out)
	}
	tree, err := spec.BuildTree("specs")
	if err != nil {
		t.Fatal(err)
	}
	node := tree.All["specs/local/fresh.md"]
	if node == nil || node.Value.Title != "Fresh" || node.Value.Author != "Tester" || node.Value.Status != spec.StatusVague {
		t.Errorf("created spec = %+v, want Fresh by Tester, vague", node)
	}
}
