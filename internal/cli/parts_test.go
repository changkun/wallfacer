// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "latere.ai/x/wallfacer/"

// The two parts of wallfacer, see specs/cloud/local-edge-and-server.md.
const (
	edge   = module + "internal/edge"
	server = module + "internal/server"
)

// What the edge runs, see specs/shared/core-api-and-clients.md.
const (
	core = module + "internal/core"
	api  = module + "internal/handler"
)

// inPart reports whether a package is the part or one below it.
func inPart(pkg, part string) bool { return pkg == part || strings.HasPrefix(pkg, part+"/") }

func TestParts(t *testing.T) {
	t.Parallel()
	all := importsOf(t)
	t.Run("only the command line knows them", func(t *testing.T) { onlyTheCommandLineKnowsThem(t, all) })
	t.Run("the server has nothing of the computer", func(t *testing.T) { theServerHasNothingOfTheComputer(t, all) })
	t.Run("the core knows of no request", func(t *testing.T) { theCoreKnowsOfNoRequest(t, all) })
	t.Run("the core signs nobody in", func(t *testing.T) { theCoreSignsNobodyIn(t, all) })
	t.Run("the code is reached through a place", func(t *testing.T) { theCodeIsReachedThroughAPlace(t, all) })
	t.Run("the files of a folder are asked of a place", theFilesOfAFolderAreAskedOfAPlace)
}

// importsOf returns what each package of the module and of its dependencies
// imports, without its tests.
func importsOf(t *testing.T) map[string][]string {
	t.Helper()
	out, err := exec.Command("go", "list", "-deps", "-f", `{{if not .Standard}}{{.ImportPath}} {{join .Imports " "}}{{end}}`, module+"...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	imports := map[string][]string{}
	for line := range strings.Lines(string(out)) {
		if fields := strings.Fields(line); len(fields) > 0 {
			imports[fields[0]] = fields[1:]
		}
	}
	for _, part := range []string{edge, server, core, api} {
		if imports[part] == nil {
			t.Fatalf("%s is not among the packages; the test no longer sees it", part)
		}
	}
	return imports
}

// reached returns every package that from needs, with the way to it.
func reached(imports map[string][]string, from string) map[string]string {
	way := map[string]string{from: from}
	for open := []string{from}; len(open) > 0; open = open[1:] {
		for _, next := range imports[open[0]] {
			if _, ok := way[next]; !ok {
				way[next] = way[open[0]] + " -> " + next
				open = append(open, next)
			}
		}
	}
	return way
}

// The core and its API know neither part, and neither part knows the other. Only
// the command line puts them together.
func onlyTheCommandLineKnowsThem(t *testing.T, all map[string][]string) {
	for pkg, imports := range all {
		for _, part := range []string{edge, server} {
			if pkg == module+"internal/cli" || inPart(pkg, part) {
				continue
			}
			for _, imp := range imports {
				if inPart(imp, part) {
					t.Errorf("%s imports %s", pkg, imp)
				}
			}
		}
	}
}

// The server runs no agent, opens no shell, holds no code and no credential for
// it. So nothing that does any of this may be in it, however far away.
func theServerHasNothingOfTheComputer(t *testing.T, all map[string][]string) {
	way := reached(all, server)
	for _, name := range []string{
		"agentsession", "core", "envconfig", "executor", "github", "handler", "harness", "pkg/gitbranch", "pkg/pty", "runner", "shipping", "workspace",
	} {
		pkg := module + "internal/" + name
		if _, exists := all[pkg]; !exists {
			t.Errorf("there is no package %s any more; name the one that took its place", pkg)
		}
		if way[pkg] != "" {
			t.Errorf("the server has %s: %s", pkg, way[pkg])
		}
	}
}

// The API is above the core. What answers requests is not in the core, however far away, and the
// core itself has nothing of HTTP.
func theCoreKnowsOfNoRequest(t *testing.T, all map[string][]string) {
	way := reached(all, core)
	for _, above := range []string{api, edge, server, module + "internal/apicontract", module + "internal/reply"} {
		if _, exists := all[above]; !exists {
			t.Errorf("there is no package %s any more; name the one that took its place", above)
		}
		if way[above] != "" {
			t.Errorf("the core has %s: %s", above, way[above])
		}
	}
	if slices.Contains(all[core], "net/http") {
		t.Errorf("%s imports net/http", core)
	}
}

// Who somebody is the core is told, as an auth.Identity. It has no library with
// which it could sign them in or check a token.
func theCoreSignsNobodyIn(t *testing.T, all map[string][]string) {
	signsIn := func(pkg string) bool {
		return pkg == "golang.org/x/oauth2" || inPart(pkg, "latere.ai/x/pkg/authkit") ||
			pkg == module+"internal/signin" || inPart(pkg, module+"internal/auth/latere")
	}
	outside := []string{
		edge, server,
		module + "internal/cli",         // `wallfacer auth login`
		module + "internal/signin",      // the sign-in itself
		module + "internal/auth/latere", // tokens of latere.ai
		module + "internal/testenv",     // keeps tests away from the login of the machine
		module + "internal/atlatere",    // whether the agent at latere.ai can work here, with the sign-in of the computer
		module + "internal/builtin",     // which works with it as other agents do with a key, in a process of its own
	}
	// The harnesses read the payload of the token that Codex keeps for itself, to
	// tell when it ends. That is no sign-in to wallfacer.
	allowed := map[string]string{module + "internal/harness": "latere.ai/x/pkg/authkit/jwt"}
	for pkg, imports := range all {
		if !strings.HasPrefix(pkg, module) || slices.ContainsFunc(outside, func(part string) bool { return inPart(pkg, part) }) {
			continue
		}
		for _, imp := range imports {
			if signsIn(imp) && allowed[pkg] != imp {
				t.Errorf("%s imports %s", pkg, imp)
			}
		}
	}
}

// besidePlaces are the packages that decide and still do something to the code of a person, or
// start an agent or a command of a project, without asking a place. Each says how. What moves behind
// internal/place leaves the list, and nothing is added to it, see specs/shared/places.md.
var besidePlaces = map[string][]string{
	"boardkey":    {"cmdexec", "pkg/gitremote"},
	"coordinator": {"pkg/gitorigin"},
	"handler":     {"pkg/gitbranch", "pkg/gitremote"},
	"look":        {"cmdexec", "pkg/gitchanges", "pkg/gitrun"},
	"runner": {
		"cmdexec", "pkg/gitbranch", "pkg/gitchanges", "pkg/gitcommit", "pkg/gitfolder", "pkg/gitorigin", "pkg/gitpast",
		"pkg/gitref", "pkg/gitremote", "pkg/gittree", "place/computer", "workcopy",
	},
}

// The core decides, and a place has the code. So neither the core nor what answers a request runs
// git or a program itself, and what else does is known.
func theCodeIsReachedThroughAPlace(t *testing.T, all map[string][]string) {
	const inside = module + "internal/"
	// gitpatch reads and writes the text of a change as well, which needs no repository.
	// Of cmdexec only git is used outside of this computer, and of pkg/shell command lines.
	reaches := func(imp string) (how string, does bool) {
		how, ours := strings.CutPrefix(imp, inside)
		if !ours {
			return "cmdexec", imp == "latere.ai/x/pkg/cmdexec"
		}
		return how, strings.HasPrefix(how, "pkg/git") && how != "pkg/gitpatch" ||
			slices.Contains([]string{"pkg/shell", "workcopy", "executor", "place/computer"}, how)
	}
	// Below the border are this computer and what it is made of. The others put a computer
	// together, or are there for tests.
	below := []string{"place/computer", "pkg", "workcopy", "executor", "edge", "cli", "migrate", "testenv", "runner/runnertest", "spec/spectest", "workspace/workspacetest",
		"newer"} // newer replaces the program itself
	for pkg, imports := range all {
		name, ours := strings.CutPrefix(pkg, inside)
		if !ours || slices.ContainsFunc(below, func(part string) bool { return inPart(name, part) }) {
			continue
		}
		var does []string
		for _, imp := range imports {
			if how, yes := reaches(imp); yes {
				does = append(does, how)
			}
		}
		slices.Sort(does)
		if want := besidePlaces[name]; !slices.Equal(does, want) {
			t.Errorf("%s reaches the code with %q, and the list has %q: ask internal/place, or take out of the list what is gone", name, does, want)
		}
	}
	for name := range besidePlaces {
		if _, exists := all[inside+name]; !exists {
			t.Errorf("there is no package %s any more; take it out of the list", name)
		}
	}
	for _, pkg := range []string{core, api, inside + "agentsession", inside + "hookfile", inside + "hooks", inside + "spec", inside + "specplace"} {
		for _, runs := range []string{"os/exec", "latere.ai/x/pkg/cmdexec", inside + "pkg/shell"} {
			if slices.Contains(all[pkg], runs) {
				t.Errorf("%s imports %s; what runs a program is behind internal/place", pkg, runs)
			}
		}
	}
}

// ownFiles are the sources that open files themselves, and why no place is asked for these.
var ownFiles = map[string]string{
	"handler/pages.go":       "a page and what it loads, sent piece by piece from the folder of its ticket, and no link leads out of it",
	"handler/whiteboard.go":  "the drawings, which are data of Wallfacer",
	"specplace/specplace.go": "the folder of the app for specs, with a record of whose they are, which is data of Wallfacer",
}

// The files in the folders of a person are where the code is. So neither the core nor what answers a
// request opens one, and what reads and writes specs does not either.
func theFilesOfAFolderAreAskedOfAPlace(t *testing.T) {
	// opens reports whether a name of a package looks at the disk. These packages have others that
	// take a path for a text or are an error.
	opens := func(pkg, name string) bool {
		switch pkg {
		case "os":
			return !slices.Contains([]string{"Environ", "ErrExist", "ErrNotExist", "Getenv"}, name)
		case "path/filepath":
			return slices.Contains([]string{"EvalSymlinks", "Glob", "Walk", "WalkDir"}, name)
		case "latere.ai/x/pkg/relpath":
			return name == "Contains" // it follows links
		}
		return slices.Contains([]string{"github.com/fsnotify/fsnotify", module + "internal/pkg/folderlist", module + "internal/pkg/wholefile"}, pkg)
	}
	own := map[string]bool{}
	for _, pkg := range []string{"core", "handler", "spec", "specplace"} {
		files, err := filepath.Glob(filepath.Join("..", pkg, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("no source of %s was found: %v", pkg, err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			name := pkg + "/" + filepath.Base(file)
			for _, used := range usedIn(t, file) {
				if !opens(used.pkg, used.name) {
					continue
				}
				own[name] = true
				if ownFiles[name] == "" {
					t.Errorf("%s uses %s of %s; the files of a folder are behind internal/place", name, used.name, used.pkg)
				}
			}
		}
	}
	for name := range ownFiles {
		if !own[name] {
			t.Errorf("%s opens no file any more; take it out of the list", name)
		}
	}
}

// A use is a name of another package in a source.
type use struct{ pkg, name string }

func usedIn(t *testing.T, path string) []use {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	imports := map[string]string{}
	for _, imp := range file.Imports {
		pkg, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		name := pkg[strings.LastIndex(pkg, "/")+1:]
		if imp.Name != nil {
			name = imp.Name.Name
		}
		imports[name] = pkg
	}
	var uses []use
	ast.Inspect(file, func(n ast.Node) bool {
		if selected, ok := n.(*ast.SelectorExpr); ok {
			if of, ok := selected.X.(*ast.Ident); ok && imports[of.Name] != "" {
				uses = append(uses, use{imports[of.Name], selected.Sel.Name})
			}
		}
		return true
	})
	return uses
}
