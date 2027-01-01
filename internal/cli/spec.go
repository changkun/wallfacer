// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/ansi"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/spec"
	"latere.ai/x/wallfacer/internal/specplace"
	"latere.ai/x/wallfacer/internal/workspace"
)

// RunSpec dispatches `wallfacer spec <subcommand> [args]`. Currently supports
// only `validate`, but structured as a subcommand hub so more spec tooling
// (status, impact, diff) can land alongside without reshaping the CLI.
func RunSpec(configDir string, args []string) {
	if len(args) == 0 {
		specUsage(os.Stderr)
		os.Exit(2)
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "validate":
		runSpecValidate(configDir, rest)
	case "new":
		runSpecNew(configDir, rest)
	case "-h", "-help", "--help":
		specUsage(os.Stdout)
	default:
		fmt.Fprintf(os.Stderr, "wallfacer spec: unknown subcommand %q\n\n", sub)
		specUsage(os.Stderr)
		os.Exit(2)
	}
}

func specUsage(w *os.File) {
	_, _ = fmt.Fprint(w, "Usage: wallfacer spec <subcommand> [flags] [args...]\n\n"+
		"Subcommands:\n"+
		"  new        Create a new spec file with valid frontmatter defaults\n"+
		"  validate   Validate one or more spec files (or all specs)\n\n"+
		"Run 'wallfacer spec <subcommand> -h' for flags.\n")
}

// runSpecValidate implements `wallfacer spec validate [flags] [paths...]`.
//
// With no positional paths, it checks all specs of the folder that the command
// runs in, wherever they are kept. When paths are given,
// validation still runs across the entire tree (cross-spec checks like
// cycle detection and unique-dispatch need the full graph) but the output
// is filtered to results for the requested files.
//
// Exit codes: 0 on clean runs (no errors; warnings are non-fatal), 1 when
// any error is reported, 2 on usage errors or tree build failure.
func runSpecValidate(configDir string, args []string) {
	fs := flag.NewFlagSet("spec validate", flag.ExitOnError)
	specsDir := fs.String("specs-dir", "", "directory with the specs (default: where those of this folder are)")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON instead of the human report")
	warnings := fs.Bool("warnings", true, "include warnings (errors are always shown)")
	_ = fs.Parse(args)

	place, err := specsOfFolder(configDir, *specsDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "wallfacer spec validate: %v\n", err)
		os.Exit(2)
	}
	tree, results, err := validateSpecs(place, fs.Args())
	if err != nil {
		fmt.Fprintf(os.Stderr, "wallfacer spec validate: %v\n", err)
		os.Exit(2)
	}
	if !*warnings {
		results = filterSeverity(results, spec.SeverityError)
	}

	errCount, warnCount := countSeverities(results)

	if *jsonOut {
		report, err := json.Marshal(map[string]any{
			"specs_dir":  cmp.Or(*specsDir, place.InGit(spec.Usual)),
			"spec_count": len(tree.All),
			"errors":     errCount,
			"warnings":   warnCount,
			"results":    results,
		}, jsonopt.Write)
		if err != nil {
			fmt.Fprintf(os.Stderr, "wallfacer spec validate: encode the report: %v\n", err)
			os.Exit(2)
		}
		fmt.Println(string(report))
	} else {
		printValidateReport(tree, results, errCount, warnCount, fs.NArg() == 0)
	}

	if errCount > 0 {
		os.Exit(1)
	}
}

// specsOfFolder returns the specs in a directory, or without one those of the
// folder that the command runs in.
func specsOfFolder(configDir, specsDir string) (spec.Place, error) {
	if specsDir != "" {
		root, err := filepath.Abs(specsDir)
		if err != nil {
			return spec.Place{}, fmt.Errorf("resolve %s: %w", specsDir, err)
		}
		return spec.Place{Code: computer.New(), Folder: filepath.Dir(root), Dir: root}, nil
	}
	here, err := os.Getwd()
	if err != nil {
		return spec.Place{}, fmt.Errorf("find the current folder: %w", err)
	}
	return workspace.NewManager(workspace.Config{Code: computer.New(), ConfigDir: configDir}).SpecsSeenFrom(here)
}

// validateSpecs checks the specs of a place and returns the findings, narrowed
// to the given paths if there are any. It fails when the tree or one of its
// directories cannot be read, and for a path that names no file of the tree.
func validateSpecs(place spec.Place, paths []string) (*spec.Tree, []spec.Result, error) {
	// A missing directory is an empty tree for Check.
	if _, err := os.Stat(place.Dir); err != nil {
		return nil, nil, fmt.Errorf("specs directory: %w", err)
	}
	tree, results, err := place.Check()
	if err != nil {
		return nil, nil, fmt.Errorf("build tree from %s: %w", place.Dir, err)
	}
	filter, err := pathFilter(paths, place, tree)
	if err != nil {
		return nil, nil, err
	}
	if filter != nil {
		results = filterResults(results, filter)
	}
	return tree, results, nil
}

// pathFilter returns the logical paths ("specs/local/foo.md") of the given
// files, or nil when none are given. A path may be absolute, relative to the
// working directory, or the logical one.
func pathFilter(paths []string, place spec.Place, tree *spec.Tree) (map[string]bool, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	wanted := make(map[string]bool, len(paths))
	for _, p := range paths {
		key, ok := specKey(p, place, tree)
		if !ok {
			return nil, fmt.Errorf("no spec file %s under %s", p, place.Dir)
		}
		wanted[key] = true
	}
	return wanted, nil
}

// specKey returns the logical path of the file p in the place and whether there
// is such a file.
func specKey(p string, place spec.Place, tree *spec.Tree) (string, bool) {
	candidates := []string{p}
	if abs, err := filepath.Abs(p); err == nil {
		candidates = []string{abs, p}
	}
	for _, candidate := range candidates {
		if f, found := spec.Find([]spec.Place{place}, candidate); found {
			return spec.LogicalPath(f.Path), true
		}
		if key := spec.LogicalPath(place.Address(candidate)); tree.All[key] != nil {
			return key, true
		}
	}
	return "", false
}

func filterResults(results []spec.Result, wanted map[string]bool) []spec.Result {
	out := make([]spec.Result, 0, len(results))
	for _, r := range results {
		if wanted[spec.LogicalPath(r.Path)] {
			out = append(out, r)
		}
	}
	return out
}

func filterSeverity(results []spec.Result, minSeverity spec.Severity) []spec.Result {
	if minSeverity != spec.SeverityError {
		return results
	}
	out := make([]spec.Result, 0, len(results))
	for _, r := range results {
		if r.Severity == spec.SeverityError {
			out = append(out, r)
		}
	}
	return out
}

func countSeverities(results []spec.Result) (errors, warnings int) {
	for _, r := range results {
		switch r.Severity {
		case spec.SeverityError:
			errors++
		case spec.SeverityWarning:
			warnings++
		}
	}
	return errors, warnings
}

// printValidateReport writes a human-readable summary grouped by spec path.
// Errors render first, then warnings, both sorted by (path, rule). fullScope
// is true when the user didn't restrict the run to specific paths — it
// adjusts the summary line to report the full tree size.
func printValidateReport(tree *spec.Tree, results []spec.Result, errCount, warnCount int, fullScope bool) {
	colour := ansi.ColourFor(os.Stdout)
	if len(results) == 0 {
		if fullScope {
			fmt.Printf("%s %d specs, no issues\n", colour.Paint(ansi.Green, "✓"), len(tree.All))
		} else {
			fmt.Printf("%s no issues\n", colour.Paint(ansi.Green, "✓"))
		}
		return
	}

	byPath := make(map[string][]spec.Result, len(results))
	for _, r := range results {
		byPath[r.Path] = append(byPath[r.Path], r)
	}
	paths := slices.Sorted(maps.Keys(byPath))

	for _, p := range paths {
		rs := byPath[p]
		slices.SortStableFunc(rs, func(a, b spec.Result) int {
			if a.Severity != b.Severity {
				if a.Severity == spec.SeverityError {
					return -1
				}
				return 1
			}
			return cmp.Compare(a.Rule, b.Rule)
		})
		label := p
		if label == "" {
			label = "(tree)"
		}
		fmt.Println(colour.Paint(ansi.Bold, label))
		for _, r := range rs {
			tag := colour.Paint(ansi.Red, "error  ")
			if r.Severity == spec.SeverityWarning {
				tag = colour.Paint(ansi.Yellow, "warning")
			}
			fmt.Printf("  %s  %-22s  %s\n", tag, r.Rule, r.Message)
		}
	}

	fmt.Println()
	fmt.Printf("%d error(s), %d warning(s)", errCount, warnCount)
	if fullScope {
		fmt.Printf(" across %d specs", len(tree.All))
	}
	fmt.Println()
}

// runSpecNew implements `wallfacer spec new <path> [flags]`. Thin argv
// parser around [spec.Scaffold] — all validation and file I/O live in
// the library so the server-side `/spec-new` directive handler and the
// CLI share one source of truth for spec frontmatter.
func runSpecNew(configDir string, args []string) {
	fs := flag.NewFlagSet("spec new", flag.ExitOnError)
	title := fs.String("title", "", "spec title (default: Title Case of the file name)")
	status := fs.String("status", "vague", "initial status (one of: "+strings.Join(statusesForHelp(), ", ")+")")
	effort := fs.String("effort", "medium", "initial effort estimate (one of: "+strings.Join(effortsForHelp(), ", ")+")")
	author := fs.String("author", "", "spec author (default: git config user.name, else 'unknown')")
	force := fs.Bool("force", false, "overwrite the file if it already exists")
	_ = fs.Parse(args)

	rest := fs.Args()
	if len(rest) != 1 {
		fmt.Fprintln(os.Stderr, "Usage: wallfacer spec new [flags] <path>")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "Path must be under a track directory, e.g. specs/default/my-feature.md.")
		fmt.Fprintln(os.Stderr, "Flags must come before the path (standard Go flag parsing).")
		os.Exit(2)
	}
	out, err := newSpec(configDir, spec.ScaffoldOptions{
		Path:   rest[0],
		Title:  *title,
		Status: spec.Status(*status),
		Effort: spec.Effort(*effort),
		Author: *author,
		Force:  *force,
	})
	if err != nil {
		// Distinguish user-input errors (usage-ish) from I/O errors for
		// the exit-code contract. stat-is-unexpected and mkdir/write
		// failures exit 1; everything else (invalid path, invalid
		// enums, name collision) exits 2 as a usage error. The "already
		// exists" case has always exited 1 historically — preserve that
		// by matching the message prefix.
		fmt.Fprintf(os.Stderr, "wallfacer spec new: %v\n", err)
		if errors.Is(err, os.ErrPermission) || strings.Contains(err.Error(), " already exists") {
			os.Exit(1)
		}
		os.Exit(2)
	}
	fmt.Printf("%s created %s\n", ansi.ColourFor(os.Stdout).Paint(ansi.Green, "✓"), out)
}

// newSpec makes a spec where those of this folder are, and returns the file. One in the app is
// committed there: nobody else would do it.
func newSpec(configDir string, o spec.ScaffoldOptions) (string, error) {
	place, err := specsOfFolder(configDir, "")
	if err != nil {
		return "", err
	}
	ctx := context.Background()
	if place.Outside() {
		if err := specplace.New(place.Code, configDir).Ready(ctx, place); err != nil {
			return "", err
		}
	}
	o.Place, o.Path = place, place.Address(o.Path)
	file, err := spec.Scaffold(o)
	if err == nil && place.Outside() {
		_, err = place.Commit(ctx, place.Person(ctx), "specs: add "+o.Path, []string{o.Path}, spec.Change{})
	}
	return file, err
}

// statusesForHelp / effortsForHelp project spec.ValidStatuses /
// ValidEfforts into string slices for inclusion in flag-help text.
func statusesForHelp() []string {
	all := spec.ValidStatuses()
	out := make([]string, len(all))
	for i, s := range all {
		out[i] = string(s)
	}
	return out
}

func effortsForHelp() []string {
	all := spec.ValidEfforts()
	out := make([]string, len(all))
	for i, e := range all {
		out[i] = string(e)
	}
	return out
}
