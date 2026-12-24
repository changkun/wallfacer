// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"cmp"
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/spec"
)

// RunSpec dispatches `wallfacer spec <subcommand> [args]`. Currently supports
// only `validate`, but structured as a subcommand hub so more spec tooling
// (status, impact, diff) can land alongside without reshaping the CLI.
func RunSpec(_ string, args []string) {
	if len(args) == 0 {
		specUsage(os.Stderr)
		os.Exit(2)
	}
	sub, rest := args[0], args[1:]
	switch sub {
	case "validate":
		runSpecValidate(rest)
	case "new":
		runSpecNew(rest)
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
		"  validate   Validate one or more spec files (or the whole specs/ tree)\n\n"+
		"Run 'wallfacer spec <subcommand> -h' for flags.\n")
}

// runSpecValidate implements `wallfacer spec validate [flags] [paths...]`.
//
// With no positional paths, it walks the `specs/` directory under the
// current working directory and reports every issue. When paths are given,
// validation still runs across the entire tree (cross-spec checks like
// cycle detection and unique-dispatch need the full graph) but the output
// is filtered to results for the requested files.
//
// Exit codes: 0 on clean runs (no errors; warnings are non-fatal), 1 when
// any error is reported, 2 on usage errors or tree build failure.
func runSpecValidate(args []string) {
	fs := flag.NewFlagSet("spec validate", flag.ExitOnError)
	specsDir := fs.String("specs-dir", "specs", "path to the specs/ root to validate")
	jsonOut := fs.Bool("json", false, "emit machine-readable JSON instead of the human report")
	warnings := fs.Bool("warnings", true, "include warnings (errors are always shown)")
	_ = fs.Parse(args)

	tree, results, err := validateSpecs(*specsDir, fs.Args())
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
			"specs_dir":  *specsDir,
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

// validateSpecs checks the tree in specsDir and returns the findings, narrowed
// to the given paths if there are any. It fails when the tree or one of its
// directories cannot be read, and for a path that names no file of the tree.
func validateSpecs(specsDir string, paths []string) (*spec.Tree, []spec.Result, error) {
	root, err := filepath.Abs(specsDir)
	if err != nil {
		return nil, nil, fmt.Errorf("resolve %s: %w", specsDir, err)
	}
	// BuildTree takes a missing directory for an empty tree.
	if _, err := os.Stat(root); err != nil {
		return nil, nil, fmt.Errorf("specs directory: %w", err)
	}
	tree, err := spec.BuildTree(root)
	if err != nil {
		return nil, nil, fmt.Errorf("build tree from %s: %w", specsDir, err)
	}
	unusable, err := unusableFiles(tree)
	if err != nil {
		return nil, nil, fmt.Errorf("build tree from %s: %w", specsDir, err)
	}
	filter, err := pathFilter(paths, root, tree)
	if err != nil {
		return nil, nil, err
	}
	results := append(spec.ValidateTree(tree, filepath.Dir(root)), unusable...)
	if filter != nil {
		results = filterResults(results, filter)
	}
	return tree, results, nil
}

// unusableFiles returns a finding for every file that is missing from the tree
// because it cannot be used, or an error when a directory could not be read.
func unusableFiles(tree *spec.Tree) ([]spec.Result, error) {
	var results []spec.Result
	for _, err := range tree.Errs {
		file, ok := errors.AsType[*spec.FileError](err)
		if !ok {
			return nil, err
		}
		results = append(results, spec.Result{
			Path:     file.Path,
			Severity: spec.SeverityError,
			Rule:     "parse",
			Message:  file.Err.Error(),
		})
	}
	return results, nil
}

// pathFilter returns the logical paths ("specs/local/foo.md") of the given
// files, or nil when none are given. A path may be absolute, relative to the
// working directory, or relative to the parent of root, the specs directory.
func pathFilter(paths []string, root string, tree *spec.Tree) (map[string]bool, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	wanted := make(map[string]bool, len(paths))
	for _, p := range paths {
		key, ok := specKey(p, root, tree)
		if !ok {
			return nil, fmt.Errorf("no spec file %s under %s", p, root)
		}
		wanted[key] = true
	}
	return wanted, nil
}

// specKey returns the logical path of the file p under root and whether there
// is such a file.
func specKey(p, root string, tree *spec.Tree) (string, bool) {
	candidates := []string{p}
	if !filepath.IsAbs(p) {
		candidates = append(candidates, filepath.Join(filepath.Dir(root), p))
	}
	for _, candidate := range candidates {
		abs, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil || !filepath.IsLocal(rel) {
			continue
		}
		key := spec.LogicalPath("specs/" + filepath.ToSlash(rel))
		if _, ok := tree.All[key]; ok {
			return key, true
		}
		if info, err := os.Stat(abs); err == nil && !info.IsDir() {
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
	if len(results) == 0 {
		if fullScope {
			fmt.Printf("%s✓%s %d specs, no issues\n", ansiGreen(), ansiReset, len(tree.All))
		} else {
			fmt.Printf("%s✓%s no issues\n", ansiGreen(), ansiReset)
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
		fmt.Printf("%s%s%s\n", ansiBold, label, ansiReset)
		for _, r := range rs {
			tag := ansiRed() + "error  "
			if r.Severity == spec.SeverityWarning {
				tag = ansiYellow() + "warning"
			}
			fmt.Printf("  %s%s  %-22s  %s\n", tag, ansiReset, r.Rule, r.Message)
		}
	}

	fmt.Println()
	fmt.Printf("%d error(s), %d warning(s)", errCount, warnCount)
	if fullScope {
		fmt.Printf(" across %d specs", len(tree.All))
	}
	fmt.Println()
}

// ANSI helpers kept as functions (not constants) so tests can swap them
// out or strip them without mutating package-level constants.
func ansiGreen() string  { return "\033[32m" }
func ansiRed() string    { return "\033[31m" }
func ansiYellow() string { return "\033[33m" }

// runSpecNew implements `wallfacer spec new <path> [flags]`. Thin argv
// parser around [spec.Scaffold] — all validation and file I/O live in
// the library so the server-side `/spec-new` directive handler and the
// CLI share one source of truth for spec frontmatter.
func runSpecNew(args []string) {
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
		fmt.Fprintln(os.Stderr, "Path must be under a track directory, e.g. specs/local/my-feature.md.")
		fmt.Fprintln(os.Stderr, "Flags must come before the path (standard Go flag parsing).")
		os.Exit(2)
	}
	path := rest[0]

	out, err := spec.Scaffold(spec.ScaffoldOptions{
		Path:   path,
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
	fmt.Printf("%s✓%s created %s\n", ansiGreen(), ansiReset, out)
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
