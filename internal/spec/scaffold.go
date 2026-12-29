// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"
)

// ScaffoldOptions controls the frontmatter fields of a new spec. Zero
// values are replaced with sensible defaults (see Scaffold). Path is the
// only required field.
type ScaffoldOptions struct {
	// Folder is the workspace folder that Path is relative to. Empty means the
	// current directory.
	Folder string

	// Path is the target spec file, e.g. "specs/local/auth-refactor.md".
	// Must end in .md and live under a track directory (specs/<track>/...).
	Path string

	// Title defaults to a title-cased version of the base filename.
	Title string

	// Status defaults to [StatusVague].
	Status Status

	// Effort defaults to [EffortMedium].
	Effort Effort

	// Author defaults to the local git user.name, or "unknown" when git
	// is unavailable or has no name configured.
	Author string

	// DependsOn is an optional list of spec paths to seed the
	// frontmatter's depends_on list. Empty renders as "depends_on: []".
	DependsOn []string

	// Now is the timestamp used for the `created` and `updated`
	// frontmatter fields. Zero means time.Now(). Tests inject a fixed
	// value here so generated content is stable.
	Now time.Time

	// Body is the text of the new file, with or without its heading. Without a text, the file
	// has an outline to fill in.
	Body string

	// Force overwrites an existing file at Path. Without it, Scaffold
	// returns an error when the path is already taken.
	Force bool
}

var (
	// ErrExists is returned for a path that is taken.
	ErrExists = errors.New("already exists")
	// ErrNotWritten is returned when the file system refuses the file.
	ErrNotWritten = errors.New("the file could not be written")
)

// Scaffold creates the spec file at opts.Path with a valid header and the given text or
// an outline, and returns where it is. It is the only place that writes
// a new spec, so an agent never composes a header itself. An error that is
// neither ErrExists nor ErrNotWritten names what is wrong with the options.
func Scaffold(opts ScaffoldOptions) (string, error) {
	if err := opts.complete(); err != nil {
		return "", err
	}
	content := RenderSkeleton(opts.Title, opts.Status, opts.Effort, opts.Author, opts.DependsOn, opts.Now)
	if text := strings.TrimSpace(opts.Body); text != "" {
		if !strings.HasPrefix(text, "# ") {
			text = "# " + opts.Title + "\n\n" + text
		}
		content = renderFrontmatter(opts.Title, opts.Status, opts.Effort, opts.Author, opts.DependsOn, opts.Now) + "\n" + text + "\n"
	}
	path := filepath.Join(opts.Folder, filepath.FromSlash(opts.Path))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", errors.Join(ErrNotWritten, err)
	}
	err := writeNew(path, content)
	if opts.Force && errors.Is(err, os.ErrExist) {
		f := File{Folder: opts.Folder, Path: filepath.ToSlash(filepath.Clean(opts.Path)), Abs: path}
		c := Change{folder: opts.Folder, turns: []turn{f.as(content)}}
		err = c.make()
	}
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("%s %w", opts.Path, ErrExists)
		}
		return "", errors.Join(ErrNotWritten, err)
	}
	return path, nil
}

// complete checks the options and fills in the defaults.
func (o *ScaffoldOptions) complete() error {
	if err := ValidateSpecPath(o.Path); err != nil {
		return err
	}
	o.Status = cmp.Or(o.Status, StatusVague)
	if !slices.Contains(ValidStatuses(), o.Status) {
		return fmt.Errorf("invalid status %q (want one of: %s)", o.Status, strings.Join(statusStrings(), ", "))
	}
	o.Effort = cmp.Or(o.Effort, EffortMedium)
	if !slices.Contains(ValidEfforts(), o.Effort) {
		return fmt.Errorf("invalid effort %q (want one of: %s)", o.Effort, strings.Join(effortStrings(), ", "))
	}
	o.Title = cmp.Or(o.Title, TitleFromFilename(o.Path))
	if o.Author == "" {
		o.Author = ResolveAuthor()
	}
	if o.Now.IsZero() {
		o.Now = time.Now()
	}
	return nil
}

// writeNew creates a file. Of two calls for one path at the same time only one
// creates it. A file that could not be written whole is removed again.
func writeNew(path, content string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(content)
	if err = errors.Join(err, f.Close()); err != nil {
		err = errors.Join(err, os.Remove(path))
	}
	return err
}

// ValidateSpecPath reports whether path is a legal spec location: must
// end in .md and sit under a non-empty track directory beneath specs/.
// Does not stat the parent directory — callers that write the file
// (e.g. [Scaffold]) are responsible for MkdirAll.
func ValidateSpecPath(path string) error {
	clean := filepath.ToSlash(filepath.Clean(path))
	if !strings.HasSuffix(clean, ".md") {
		return fmt.Errorf("path must end in .md, got %q", path)
	}
	parts := strings.Split(clean, "/")
	if len(parts) < 3 || parts[0] != "specs" {
		return fmt.Errorf("path must be under a track directory, e.g. specs/default/my-feature.md (got %q)", path)
	}
	if strings.TrimSpace(parts[1]) == "" {
		return fmt.Errorf("track directory (specs/<track>/...) is required")
	}
	return nil
}

// TitleFromFilename turns "my-new-feature.md" into "My New Feature".
// Strips the extension, splits on hyphens/underscores, and title-cases
// each word. Non-ASCII input is passed through unchanged aside from
// whitespace handling.
func TitleFromFilename(path string) string {
	base := filepath.Base(path)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	parts := strings.FieldsFunc(base, func(r rune) bool {
		return r == '-' || r == '_'
	})
	for i, p := range parts {
		if p == "" {
			continue
		}
		runes := []rune(p)
		runes[0] = unicode.ToUpper(runes[0])
		parts[i] = string(runes)
	}
	if len(parts) == 0 {
		return base
	}
	return strings.Join(parts, " ")
}

// resolveAuthorTimeout bounds the git call in ResolveAuthor. Reading one
// configuration value takes milliseconds; the bound is for a git that does
// not return, such as one waiting on a stalled home directory.
const resolveAuthorTimeout = 5 * time.Second

// ResolveAuthor returns the local git user.name. Falls back to
// "unknown" when git is not installed, does not answer within
// resolveAuthorTimeout, or no name is configured, so Scaffold remains usable
// in throwaway environments. It takes no context: the callers build a spec
// file's frontmatter and carry none, and the call bounds itself.
//
//nolint:contextcheck // a local configuration read that bounds itself
func ResolveAuthor() string {
	ctx, cancel := context.WithTimeout(context.Background(), resolveAuthorTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "config", "user.name").Output()
	if err == nil {
		if name := strings.TrimSpace(string(out)); name != "" {
			return name
		}
	}
	return "unknown"
}

// RenderSkeleton produces the full file content — frontmatter plus a
// minimal body skeleton. Exposed so callers that want the generated
// bytes without writing to disk (tests, dry-runs) can reuse the same
// renderer. dependsOn nil/empty renders as `depends_on: []`; non-empty
// renders as a YAML list.
func RenderSkeleton(title string, status Status, effort Effort, author string, dependsOn []string, now time.Time) string {
	var b strings.Builder
	b.WriteString(renderFrontmatter(title, status, effort, author, dependsOn, now))
	b.WriteString("\n")
	b.WriteString("# " + title + "\n\n")
	b.WriteString("## Problem\n\n")
	b.WriteString("<!-- What problem does this spec address? Why now? -->\n\n")
	b.WriteString("## Design\n\n")
	b.WriteString("<!-- High-level approach. Key decisions and trade-offs. -->\n\n")
	b.WriteString("## Acceptance\n\n")
	b.WriteString("<!-- How will we know this is done? Tests, behavior changes, files touched. -->\n")
	return b.String()
}

// renderFrontmatter produces just the `---`-delimited YAML frontmatter block
// (ending in "---\n", no trailing blank line). Shared by [RenderSkeleton] (new
// specs) and [InjectFrontmatter] (migrating frontmatter-less files), so both
// emit byte-identical frontmatter. dependsOn nil/empty renders `depends_on: []`.
func renderFrontmatter(title string, status Status, effort Effort, author string, dependsOn []string, now time.Time) string {
	date := now.Format("2006-01-02")
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + yamlScalar(title) + "\n")
	b.WriteString("status: " + string(status) + "\n")
	if len(dependsOn) == 0 {
		b.WriteString("depends_on: []\n")
	} else {
		b.WriteString("depends_on:\n")
		for _, d := range dependsOn {
			b.WriteString("  - " + d + "\n")
		}
	}
	b.WriteString("affects: []\n")
	b.WriteString("effort: " + string(effort) + "\n")
	b.WriteString("created: " + date + "\n")
	b.WriteString("updated: " + date + "\n")
	b.WriteString("author: " + yamlScalar(author) + "\n")
	b.WriteString("dispatched_task_id: null\n")
	b.WriteString("---\n")
	return b.String()
}

// yamlScalar encodes s as a YAML scalar safe to inline into frontmatter.
// Plain scalars (e.g. filename-derived titles like "Add login form") pass
// through byte-identical; values that would break parsing (colon-space,
// leading flow indicators like "[", etc.) get quoted by yaml.v3. This
// prevents agent-controlled titles/authors from producing frontmatter that
// fails ParseBytes and silently drops the spec from the tree.
func yamlScalar(s string) string {
	out, err := yaml.Marshal(s)
	if err != nil {
		// Fallback: should not happen for a plain string. Double-quote.
		return strconv.Quote(s)
	}
	return strings.TrimRight(string(out), "\n")
}

// statusStrings returns all valid Status values as strings, for use in
// error messages. Kept package-private; external callers who need this
// list should project [ValidStatuses] themselves.
func statusStrings() []string {
	all := ValidStatuses()
	out := make([]string, len(all))
	for i, s := range all {
		out[i] = string(s)
	}
	return out
}

// effortStrings is the Effort analog of statusStrings.
func effortStrings() []string {
	all := ValidEfforts()
	out := make([]string, len(all))
	for i, e := range all {
		out[i] = string(e)
	}
	return out
}
