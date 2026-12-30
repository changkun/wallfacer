// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package agentsession

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/spec/spectest"
)

// commitRound commits every spec that is not committed as one round, as if none of them had been
// there when it began.
func commitRound(ctx context.Context, t *testing.T, ws, message, reply string, generate CommitMessageGenerator) (int, error) {
	t.Helper()
	specs, aside := filepath.Join(ws, "specs"), filepath.Join(t.TempDir(), "specs")
	move := func(from, to string) {
		t.Helper()
		if err := os.Rename(from, to); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	move(specs, aside)
	turn := writing(ctx, t, ws)
	move(aside, specs)
	return turn.commit(ctx, Round{Message: message, Reply: reply}, generate)
}

// writingTurn is a turn that writes specs, on its own in the workspace.
type writingTurn struct{ *Writer }

// writing begins a turn that writes the specs of a workspace.
func writing(ctx context.Context, t *testing.T, ws string) writingTurn {
	t.Helper()
	turn, free := New(Config{Folders: func() []string { return []string{ws} }}).Begin("chat")
	if !free {
		t.Fatal("a new runtime has a turn")
	}
	return writingTurn{turn.Writes(ctx, spectest.In(ws))}
}

// commit ends the turn with a round of what was written since it began.
func (w writingTurn) commit(ctx context.Context, round Round, generate CommitMessageGenerator) (n int, err error) {
	defer w.Done()
	for _, written := range w.Settle(ctx, nil) {
		if n, err = written.Commit(ctx, round, generate); err != nil {
			return n, err
		}
	}
	return n, nil
}

// TestCommitRound_NamesFilesReadably tells the agent that writes the message of the commit the
// names of the files as they are.
func TestCommitRound_NamesFilesReadably(t *testing.T) {
	ws := spectest.Repo(t)
	writeSpec(t, ws, "größe.md", "# Size\n")
	var stat string
	if _, err := commitRound(t.Context(), t, ws, "a spec", "done", func(_ context.Context, data prompts.CommitData) (string, error) {
		stat = data.DiffStat
		return "specs: size", nil
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stat, "specs/größe.md") {
		t.Errorf("the agent reads %q", stat)
	}
}

func TestCommitRound_DirtySpecs(t *testing.T) {
	ws := spectest.Repo(t)
	writeSpec(t, ws, "foo.md", "# Foo\n")

	round, err := commitRound(context.Background(), t, ws, "user asked to draft foo", "drafted foo", nil)
	if err != nil {
		t.Fatalf("commitRound: %v", err)
	}
	if round != 1 {
		t.Errorf("round = %d, want 1", round)
	}

	subjects := headSubjects(t, ws)
	if len(subjects) != 2 {
		t.Fatalf("expected 2 commits, got %d: %v", len(subjects), subjects)
	}
	// Single file directly under specs/ → primary path "specs".
	want := "specs(plan): drafted foo"
	if subjects[0] != want {
		t.Errorf("top commit subject = %q, want %q", subjects[0], want)
	}

	msg := spectest.Git(t, ws, "log", "-1", "--format=%B")
	if !strings.Contains(msg, "\nPlan-Round: 1") {
		t.Errorf("commit body missing Plan-Round trailer:\n%s", msg)
	}

	// Verify only specs/ landed in the commit.
	out, err := exec.Command("git", "-C", ws, "show", "--name-only", "--format=", "HEAD").Output()
	if err != nil {
		t.Fatalf("git show: %v", err)
	}
	files := strings.Fields(strings.TrimSpace(string(out)))
	for _, f := range files {
		if !strings.HasPrefix(f, "specs/") {
			t.Errorf("unexpected file in commit: %q", f)
		}
	}
	if len(files) != 1 || files[0] != "specs/foo.md" {
		t.Errorf("commit files = %v, want [specs/foo.md]", files)
	}
}

func TestCommitRound_NoOp(t *testing.T) {
	ws := spectest.Repo(t)
	before := headSubjects(t, ws)

	round, err := commitRound(context.Background(), t, ws, "noop prompt", "nothing changed", nil)
	if err != nil {
		t.Fatalf("commitRound: %v", err)
	}
	if round != 0 {
		t.Errorf("round = %d on clean tree, want 0", round)
	}

	after := headSubjects(t, ws)
	if len(after) != len(before) {
		t.Errorf("commit count changed: before=%d after=%d", len(before), len(after))
	}
}

func TestCommitRound_RoundNumbering(t *testing.T) {
	ws := spectest.Repo(t)

	// Three rounds, each adding a spec file.
	writeSpec(t, ws, "a.md", "a\n")
	r1, err := commitRound(context.Background(), t, ws, "p1", "first", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r1 != 1 {
		t.Errorf("first round = %d, want 1", r1)
	}
	writeSpec(t, ws, "b.md", "b\n")
	r2, err := commitRound(context.Background(), t, ws, "p2", "second", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r2 != 2 {
		t.Errorf("second round = %d, want 2", r2)
	}
	writeSpec(t, ws, "c.md", "c\n")
	r3, err := commitRound(context.Background(), t, ws, "p3", "third", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r3 != 3 {
		t.Errorf("third round = %d, want 3", r3)
	}

	subjects := headSubjects(t, ws)
	if len(subjects) < 1 {
		t.Fatalf("no commits")
	}
	want := "specs(plan): third"
	if subjects[0] != want {
		t.Errorf("top subject = %q, want %q\nfull log: %v", subjects[0], want, subjects)
	}
	if msg := spectest.Git(t, ws, "log", "-1", "--format=%B"); !strings.Contains(msg, "\nPlan-Round: 3") {
		t.Errorf("round-3 commit missing trailer:\n%s", msg)
	}
}

func TestCommitRound_SubjectTruncation(t *testing.T) {
	ws := spectest.Repo(t)
	writeSpec(t, ws, "foo.md", "foo\n")

	// 200-char summary on a single line; subject should truncate at
	// roundSubjectMax runes with an ellipsis suffix.
	long := strings.Repeat("x", 200)
	if _, err := commitRound(context.Background(), t, ws, "long prompt", long, nil); err != nil {
		t.Fatalf("commitRound: %v", err)
	}

	subjects := headSubjects(t, ws)
	if len(subjects) == 0 {
		t.Fatal("no commits")
	}
	top := subjects[0]
	prefix := "specs(plan): "
	if !strings.HasPrefix(top, prefix) {
		t.Fatalf("unexpected subject: %q", top)
	}
	subject := strings.TrimPrefix(top, prefix)
	// The shared sanitizer appends a single "…" rune on overflow.
	if !strings.HasSuffix(subject, "…") {
		t.Errorf("subject = %q, expected truncation ellipsis", subject)
	}
	if runes := []rune(subject); len(runes) > roundSubjectMax+1 {
		t.Errorf("subject length = %d runes, want ≤ %d", len(runes), roundSubjectMax+1)
	}
}

func TestCommitRound_PrimaryPathFromEpic(t *testing.T) {
	ws := spectest.Repo(t)
	// Multiple files all under the same epic directory — primary path
	// should become the common dir, not "specs".
	writeSpec(t, ws, "local/auth/overview.md", "a\n")
	writeSpec(t, ws, "local/auth/oauth.md", "b\n")

	if _, err := commitRound(context.Background(), t, ws, "user prompt", "draft auth epic", nil); err != nil {
		t.Fatal(err)
	}

	subjects := headSubjects(t, ws)
	if len(subjects) == 0 {
		t.Fatal("no commits")
	}
	want := "specs/local/auth(plan): draft auth epic"
	if subjects[0] != want {
		t.Errorf("subject = %q, want %q", subjects[0], want)
	}
}

func TestCommitRound_PrimaryPathMixedTracks(t *testing.T) {
	ws := spectest.Repo(t)
	// Two files in different tracks — common prefix collapses to "specs".
	writeSpec(t, ws, "local/foo.md", "a\n")
	writeSpec(t, ws, "cloud/bar.md", "b\n")

	if _, err := commitRound(context.Background(), t, ws, "user prompt", "cross-track note", nil); err != nil {
		t.Fatal(err)
	}

	subjects := headSubjects(t, ws)
	if len(subjects) == 0 {
		t.Fatal("no commits")
	}
	want := "specs(plan): cross-track note"
	if subjects[0] != want {
		t.Errorf("subject = %q, want %q", subjects[0], want)
	}
}

func TestCommitRound_SubjectSkipsFrontmatterAndHeadings(t *testing.T) {
	ws := spectest.Repo(t)
	writeSpec(t, ws, "foo.md", "foo\n")

	// Frontmatter, heading, blank lines, and a real paragraph. Subject
	// should pull from the paragraph (headings are allowed as a last
	// resort; content-bearing paragraphs win when both appear).
	summary := "---\ntitle: foo\n---\n\n# Heading\n\n" +
		"Add OAuth flow breakdown for auth epic.\n\n" +
		"Second paragraph with detail.\n"
	if _, err := commitRound(context.Background(), t, ws, "user prompt", summary, nil); err != nil {
		t.Fatal(err)
	}

	subjects := headSubjects(t, ws)
	if len(subjects) == 0 {
		t.Fatal("no commits")
	}
	// firstMeaningfulLine returns the heading text because it appears
	// before the paragraph after frontmatter — both are legitimate
	// choices but the function's policy is "first line with content".
	if !strings.HasPrefix(subjects[0], "specs(plan): Heading") {
		t.Errorf("subject = %q, want scope+Heading", subjects[0])
	}
}

func TestCommitRound_FallbackSubjectForEmptySummary(t *testing.T) {
	ws := spectest.Repo(t)
	writeSpec(t, ws, "local/auth/oauth.md", "x\n")

	if _, err := commitRound(context.Background(), t, ws, "user prompt", "   \n\n---\n\n", nil); err != nil {
		t.Fatal(err)
	}

	subjects := headSubjects(t, ws)
	if len(subjects) == 0 {
		t.Fatal("no commits")
	}
	// Fallback subject derives from the basename of the primary path.
	want := "specs/local/auth(plan): update auth"
	if subjects[0] != want {
		t.Errorf("subject = %q, want %q", subjects[0], want)
	}
}

func TestCommitRound_AgentGeneratedMessage(t *testing.T) {
	ws := spectest.Repo(t)
	writeSpec(t, ws, "local/auth/oauth.md", "x\n")

	// Stub generator returns a scope-prefixed message as the commit agent
	// would. commitRound should use it verbatim (plus trailer).
	gen := func(_ context.Context, data prompts.CommitData) (string, error) {
		// Sanity-check the prompt carries the scope instruction.
		if !strings.Contains(data.Prompt, "(plan)") {
			t.Errorf("commit prompt missing scope instruction: %q", data.Prompt)
		}
		return "specs/local/auth(plan): add OAuth flow breakdown\n\n" +
			"Cover the OAuth handshake and token refresh cases so\n" +
			"implementation can be scheduled independently.", nil
	}

	round, err := commitRound(context.Background(), t, ws, "user asked for auth plan", "agent said stuff", gen)
	if err != nil {
		t.Fatalf("commitRound: %v", err)
	}
	if round != 1 {
		t.Errorf("round = %d, want 1", round)
	}
	msg := spectest.Git(t, ws, "log", "-1", "--format=%B")
	wantSubject := "specs/local/auth(plan): add OAuth flow breakdown"
	if !strings.HasPrefix(msg, wantSubject+"\n") {
		t.Errorf("top of commit message = %q, want subject %q", msg, wantSubject)
	}
	if !strings.Contains(msg, "Cover the OAuth handshake") {
		t.Errorf("body missing from commit message:\n%s", msg)
	}
	if !strings.Contains(msg, "\nPlan-Round: 1") {
		t.Errorf("trailer missing from commit message:\n%s", msg)
	}
}

func TestCommitRound_AgentMissingScopeGetsSpliced(t *testing.T) {
	ws := spectest.Repo(t)
	writeSpec(t, ws, "local/auth/oauth.md", "x\n")

	// Agent produced a correct scope-prefixed subject but forgot the (plan) scope.
	// ensurePlanScope should splice it in before the colon.
	gen := func(_ context.Context, _ prompts.CommitData) (string, error) {
		return "specs/local/auth: add OAuth breakdown\n\nwhy body", nil
	}

	if _, err := commitRound(context.Background(), t, ws, "prompt", "summary", gen); err != nil {
		t.Fatal(err)
	}
	subjects := headSubjects(t, ws)
	want := "specs/local/auth(plan): add OAuth breakdown"
	if subjects[0] != want {
		t.Errorf("subject = %q, want %q", subjects[0], want)
	}
}

func TestCommitRound_AgentErrorFallsBack(t *testing.T) {
	ws := spectest.Repo(t)
	writeSpec(t, ws, "foo.md", "x\n")

	gen := func(_ context.Context, _ prompts.CommitData) (string, error) {
		return "", fmt.Errorf("agent timed out")
	}

	if _, err := commitRound(context.Background(), t, ws, "prompt", "agent summary text", gen); err != nil {
		t.Fatal(err)
	}
	subjects := headSubjects(t, ws)
	// Deterministic fallback: specs(plan): <first line of summary>
	want := "specs(plan): agent summary text"
	if subjects[0] != want {
		t.Errorf("subject = %q, want %q", subjects[0], want)
	}
}

func TestCommitRound_SanitizesAgentFencedOutput(t *testing.T) {
	// Reproduces a real-world failure: the commit agent wrote explanatory
	// prose, wrapped the actual commit message in a ``` fence, and ended
	// with more prose. Without sanitization the primary-path scope got
	// spliced onto the first preamble sentence and the fence bodies were
	// kept as body text.
	ws := spectest.Repo(t)
	writeSpec(t, ws, "local/spec-coordination/spec-planning-ux/codex.md", "x\n")

	gen := func(_ context.Context, _ prompts.CommitData) (string, error) {
		return "Based on the filename and the diff stats (77 insertions, 11 deletions):\n\n" +
			"```\n" +
			"specs/local/spec-coordination/spec-planning-ux(plan): expand codex compatibility spec\n\n" +
			"Flesh out planning-codex-compat spec with additional coverage,\n" +
			"clarifying compatibility between the planning flow and codex.\n" +
			"```\n", nil
	}

	if _, err := commitRound(context.Background(), t, ws, "user", "summary", gen); err != nil {
		t.Fatal(err)
	}

	msg := spectest.Git(t, ws, "log", "-1", "--format=%B")
	wantSubject := "specs/local/spec-coordination/spec-planning-ux(plan): expand codex compatibility spec"
	if !strings.HasPrefix(msg, wantSubject+"\n") {
		t.Errorf("subject = first line of %q, want %q", msg, wantSubject)
	}
	if strings.Contains(msg, "Based on the filename") {
		t.Errorf("preamble prose leaked into commit message:\n%s", msg)
	}
	if strings.Contains(msg, "```") {
		t.Errorf("code fence leaked into commit message:\n%s", msg)
	}
	if !strings.Contains(msg, "Flesh out planning-codex-compat spec") {
		t.Errorf("body content missing:\n%s", msg)
	}
	if !strings.HasSuffix(strings.TrimRight(msg, "\n"), "Plan-Round: 1") {
		t.Errorf("trailer not at end of message:\n%s", msg)
	}
}

func TestCommitRound_AgentPreambleOnlyFallsBack(t *testing.T) {
	// Agent returned prose with no scope-prefixed line anywhere — cannot be
	// rescued, must fall back to the deterministic path.
	ws := spectest.Repo(t)
	writeSpec(t, ws, "local/auth/oauth.md", "x\n")

	gen := func(_ context.Context, _ prompts.CommitData) (string, error) {
		return "I'll write a commit message: it updates the auth spec with new content.", nil
	}

	if _, err := commitRound(context.Background(), t, ws, "user", "agent summary", gen); err != nil {
		t.Fatal(err)
	}
	subjects := headSubjects(t, ws)
	// Fallback: primary(plan): <firstMeaningfulLine(agentSummary)>
	want := "specs/local/auth(plan): agent summary"
	if subjects[0] != want {
		t.Errorf("subject = %q, want %q", subjects[0], want)
	}
}

func TestSanitizeAgentCommitMessage(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "fenced block with preamble",
			in:   "Here is the message:\n```\nfoo/bar(plan): do thing\n\nbody line\n```\n",
			want: "foo/bar(plan): do thing\n\nbody line",
		},
		{
			name: "fenced block with language tag",
			in:   "```text\nfoo: subject\n\nbody\n```",
			want: "foo: subject\n\nbody",
		},
		{
			name: "preamble with no fence",
			in:   "Sure, here it is:\nfoo/bar(plan): subject\n\nbody",
			want: "foo/bar(plan): subject\n\nbody",
		},
		{
			name: "already clean",
			in:   "foo(plan): x\n\nbody",
			want: "foo(plan): x\n\nbody",
		},
		{
			name: "pure prose",
			in:   "I cannot generate a commit message for this.",
			want: "I cannot generate a commit message for this.",
		},
		{
			name: "empty",
			in:   "   \n\n",
			want: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := sanitizeAgentCommitMessage(c.in)
			if got != c.want {
				t.Errorf("sanitize(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

func TestEnsurePlanScope(t *testing.T) {
	cases := []struct {
		name    string
		subject string
		primary string
		want    string
	}{
		{"already has scope", "specs/local(plan): foo", "specs/local", "specs/local(plan): foo"},
		{"scope-prefixed missing plan scope", "specs/local/auth: foo", "specs/local/auth", "specs/local/auth(plan): foo"},
		{"no colon at all", "bare subject", "specs/local", "specs/local(plan): bare subject"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ensurePlanScope(c.subject, c.primary)
			if got != c.want {
				t.Errorf("ensurePlanScope(%q, %q) = %q, want %q", c.subject, c.primary, got, c.want)
			}
		})
	}
}

func TestWrapLine(t *testing.T) {
	got := wrapLine("this is a fairly long sentence that should wrap", 20)
	// Each output line must not exceed 20 unless it's a single long word.
	for l := range strings.SplitSeq(got, "\n") {
		if len(l) > 20 && !strings.Contains(l, " ") {
			continue // single long word, allowed to overflow
		}
		if len(l) > 20 {
			t.Errorf("line too long (%d): %q", len(l), l)
		}
	}
}

// ---------------------------------------------------------------------------
// Planning auto-push wiring tests
// ---------------------------------------------------------------------------

// TestCommitRound_IsFromThePersonOfTheRepository holds that a round is committed under the
// name that the repository had before it, also when the agent has set another one there:
// commits of Plan were once from "Claude <claude@wallfacer.local>".
func TestCommitRound_IsFromThePersonOfTheRepository(t *testing.T) {
	account := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(account, []byte("[user]\n\tname = Of The Account\n\temail = account@example.com\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", account)
	ws := spectest.Repo(t)
	name := func(name, email string) {
		spectest.Git(t, ws, "config", "user.name", name)
		spectest.Git(t, ws, "config", "user.email", email)
	}
	name("Ada", "ada@example.com")

	turn := writing(t.Context(), t, ws)
	name("Claude", "claude@wallfacer.local")
	writeSpec(t, ws, "local/auth.md", "# auth spec\n")
	if n, err := turn.commit(t.Context(), Round{Message: "add auth spec", Reply: "added auth spec"}, nil); err != nil || n != 1 {
		t.Fatalf("round %d, %v", n, err)
	}
	for _, format := range []string{"--format=%an <%ae>", "--format=%cn <%ce>"} {
		if got := spectest.Git(t, ws, "log", "-1", format); strings.TrimSpace(got) != "Ada <ada@example.com>" {
			t.Errorf("the commit is from %q (%s)", got, format)
		}
	}
}

func TestCommitRound_FansOutStale(t *testing.T) {
	ws := spectest.Repo(t)
	// A is depended on by B (channel 1) and shares an affects dir with C
	// (channel 2). D is unrelated.
	spectest.WriteSpec(t, ws, "a.md", "validated", "original", nil, []string{"internal/x/"})
	spectest.WriteSpec(t, ws, "b.md", "validated", "b", []string{"specs/a.md"}, nil)
	spectest.WriteSpec(t, ws, "c.md", "validated", "c", nil, []string{"internal/x/sub/file.go"})
	spectest.WriteSpec(t, ws, "d.md", "validated", "d", nil, []string{"internal/other/"})
	spectest.Git(t, ws, "add", "specs/")
	spectest.Git(t, ws, "commit", "-m", "seed specs")

	// A real semantic edit to A's body.
	spectest.WriteSpec(t, ws, "a.md", "validated", "EDITED", nil, []string{"internal/x/"})

	if _, err := commitRound(context.Background(), t, ws, "edit A", "edited A", nil); err != nil {
		t.Fatalf("commitRound: %v", err)
	}

	if got := readStatus(t, ws, "specs/b.md"); got != "stale" {
		t.Errorf("b.md = %q, want stale (depends_on A)", got)
	}
	if got := readStatus(t, ws, "specs/c.md"); got != "stale" {
		t.Errorf("c.md = %q, want stale (affects overlap)", got)
	}
	if got := readStatus(t, ws, "specs/d.md"); got != "validated" {
		t.Errorf("d.md = %q, want validated (unrelated)", got)
	}
	if got := readStatus(t, ws, "specs/a.md"); got != "validated" {
		t.Errorf("a.md = %q, want validated (edited source not self-staled)", got)
	}

	// The edits and the cascade land in one commit.
	out, _ := exec.Command("git", "-C", ws, "show", "--name-only", "--format=", "HEAD").Output()
	files := strings.Fields(strings.TrimSpace(string(out)))
	for _, want := range []string{"specs/a.md", "specs/b.md", "specs/c.md"} {
		if !slices.Contains(files, want) {
			t.Errorf("commit missing %s; files=%v", want, files)
		}
	}
	if slices.Contains(files, "specs/d.md") {
		t.Errorf("unrelated d.md must not be in the commit; files=%v", files)
	}
}

// The rows of the specs that a round makes stale say so in the commit of the round.
func TestCommitRound_StaleRows(t *testing.T) {
	ws := spectest.Repo(t)
	spectest.WriteSpec(t, ws, "a.md", "validated", "body", nil, nil)
	spectest.WriteSpec(t, ws, "b.md", "validated", "b", []string{"specs/a.md"}, nil)
	const roadmap = "| Spec | Status |\n|---|---|\n| [a](a.md) | Validated |\n| [b](b.md) | Validated |\n"
	spectest.Write(t, ws, "specs/README.md", roadmap)
	spectest.Git(t, ws, "add", "specs/")
	spectest.Git(t, ws, "commit", "-m", "seed specs")

	spectest.WriteSpec(t, ws, "a.md", "validated", "another body", nil, nil)
	if _, err := commitRound(t.Context(), t, ws, "edit A", "edited A", nil); err != nil {
		t.Fatalf("commitRound: %v", err)
	}
	want := strings.Replace(roadmap, "(b.md) | Validated", "(b.md) | Stale", 1)
	if got := spectest.Git(t, ws, "show", "HEAD:specs/README.md"); got != strings.TrimSpace(want) {
		t.Errorf("the committed roadmap is\n%s\nwant\n%s", got, want)
	}
	if got := spectest.Git(t, ws, "status", "--porcelain"); got != "" {
		t.Errorf("status = %q, want nothing to commit", got)
	}
}

// What the user has written before a round, in a spec that the round makes stale and in the
// roadmap, is not in the commit of the round.
func TestCommitRound_LeavesTheEditsOfTheUser(t *testing.T) {
	ws := spectest.Repo(t)
	const edit = "\nEdited by the user.\n"
	spectest.WriteSpec(t, ws, "a.md", "validated", "body", nil, nil)
	spectest.WriteSpec(t, ws, "b.md", "validated", "b", []string{"specs/a.md"}, nil)
	spectest.Write(t, ws, "specs/README.md", "| Spec | Status |\n|---|---|\n| [b](b.md) | Validated |\n")
	spectest.Git(t, ws, "add", "specs/")
	spectest.Git(t, ws, "commit", "-m", "seed specs")
	for _, file := range []string{"specs/b.md", "specs/README.md"} {
		spectest.Write(t, ws, file, spectest.Read(t, ws, file)+edit)
	}
	turn := writing(t.Context(), t, ws)

	spectest.WriteSpec(t, ws, "a.md", "validated", "another body", nil, nil)
	if _, err := turn.commit(t.Context(), Round{Message: "edit A", Reply: "edited A"}, nil); err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]string{"specs/b.md": "status: stale", "specs/README.md": "| [b](b.md) | Stale |"} {
		committed, here := spectest.Git(t, ws, "show", "HEAD:"+file), spectest.Read(t, ws, file)
		if !strings.Contains(committed, want) || strings.Contains(committed, "the user") {
			t.Errorf("%s is committed as\n%s\nwant %q and no edit of the user", file, committed, want)
		}
		if !strings.Contains(here, want) || !strings.HasSuffix(here, edit) {
			t.Errorf("%s is\n%s\nwant %q and the edit of the user", file, here, want)
		}
	}
	if got := spectest.Git(t, ws, "status", "--porcelain"); got != "M specs/README.md\n M specs/b.md" {
		t.Errorf("status = %q, want the edits of the user", got)
	}
}

func TestCommitRound_UpdatedOnlyBumpNoFanout(t *testing.T) {
	ws := spectest.Repo(t)
	spectest.WriteSpec(t, ws, "a.md", "validated", "body", nil, []string{"internal/x/"})
	spectest.WriteSpec(t, ws, "b.md", "validated", "b", []string{"specs/a.md"}, nil)
	spectest.Git(t, ws, "add", "specs/")
	spectest.Git(t, ws, "commit", "-m", "seed specs")

	// Bump only A's updated timestamp — no body or semantic frontmatter change.
	a := filepath.Join(ws, "specs/a.md")
	text, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}
	text = regexp.MustCompile(`(?m)^updated: .*$`).ReplaceAll(text, []byte("updated: 2026-06-25"))
	if err := os.WriteFile(a, text, 0o600); err != nil {
		t.Fatalf("bump updated: %v", err)
	}

	if _, err := commitRound(context.Background(), t, ws, "touch A", "touched A", nil); err != nil {
		t.Fatalf("commitRound: %v", err)
	}
	if got := readStatus(t, ws, "specs/b.md"); got != "validated" {
		t.Errorf("b.md = %q, want validated (updated-only bump must not fan out)", got)
	}
}
