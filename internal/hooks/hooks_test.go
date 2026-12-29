// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/testenv/testrepo"
)

// run runs a hook in a repository of its own, with script as its command.
func run(ctx context.Context, t *testing.T, hook hooks.Hook, script string) (hooks.Outcome, string, error) {
	t.Helper()
	repo := testrepo.New(t, "app/src/a.txt", "a\n")
	hook.Run = testrepo.Command(t, repo, script)
	var out hooks.Output
	how, err := hook.Exec(ctx, hooks.Work{
		Task: "t-1", Moment: hooks.Landing, Folder: "/of/the/person", Copy: repo, Base: "b1", Commit: "c1",
	}, &out)
	return how, out.String(), err
}

func TestExec_WhatACommandIsGiven(t *testing.T) {
	t.Setenv("WALLFACER_SERVER_API_KEY", "ours")
	t.Setenv("OF_THE_PERSON", "theirs")
	how, said, err := run(t.Context(), t, hooks.Hook{}, `echo "$WALLFACER_MOMENT|$WALLFACER_TASK|$WALLFACER_FOLDER|$WALLFACER_BASE|$WALLFACER_COMMIT"; `+
		`echo "[$WALLFACER_SERVER_API_KEY] $OF_THE_PERSON $NO_COLOR $GIT_TERMINAL_PROMPT"; printf '\033[31mred\033[0m\n'`)
	if want := "landing|t-1|/of/the/person|b1|c1\n[] theirs 1 0\nred"; how != hooks.Passed || err != nil || said != want {
		t.Errorf("%s, %v:\n%s\nwant\n%s", how, err, said, want)
	}
}

func TestExec_RunsBelowTheRepository(t *testing.T) {
	repo := testrepo.New(t, "app/src/a.txt", "a\n")
	var out hooks.Output
	how, err := hooks.Hook{Run: "git rev-parse --show-prefix", Within: "app/src"}.Exec(t.Context(), hooks.Work{Copy: repo}, &out)
	if how != hooks.Passed || out.String() != "app/src/" {
		t.Errorf("%s, %v in %q", how, err, out.String())
	}
	how, err = hooks.Hook{Run: "git status", Within: "gone"}.Exec(t.Context(), hooks.Work{Copy: repo}, &out)
	if how != hooks.Impossible || !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "gone") {
		t.Errorf("in a folder that is not there: %s, %v", how, err)
	}
}

func TestExec_HowARunEnds(t *testing.T) {
	late, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	stopped, stop := context.WithCancelCause(t.Context())
	stop(errors.New("taken out"))
	for name, c := range map[string]struct {
		ctx    context.Context
		script string
		want   hooks.Outcome
		says   string
	}{
		"passes":           {t.Context(), "echo fine", hooks.Passed, ""},
		"fails":            {t.Context(), "echo wrong; exit 3", hooks.Failed, "3"},
		"has no program":   {t.Context(), "exit 127", hooks.Impossible, "127"},
		"may not run it":   {t.Context(), "exit 126", hooks.Impossible, "126"},
		"takes too long":   {late, "sleep 60", hooks.Impossible, "deadline"},
		"is ended by hand": {stopped, "echo fine", hooks.Stopped, "taken out"},
	} {
		t.Run(name, func(t *testing.T) {
			how, said, err := run(c.ctx, t, hooks.Hook{}, c.script)
			if how != c.want {
				t.Errorf("%s, want %s (%v, %s)", how, c.want, err, said)
			}
			if (err == nil) != (c.says == "") || err != nil && !strings.Contains(err.Error(), c.says) {
				t.Errorf("error %v, want one with %q", err, c.says)
			}
		})
	}
}

func TestOutput_KeepsTheBeginningAndTheEnd(t *testing.T) {
	var out hooks.Output
	write := func(text string) {
		if n, err := out.Write([]byte(text)); err != nil || n != len(text) {
			t.Fatalf("wrote %d of %d: %v", n, len(text), err)
		}
	}
	write("\nfirst\n")
	write(strings.Repeat("日本語\n", 1000))
	if got := out.String(); strings.Contains(got, "left out") || !strings.HasPrefix(got, "first\n日本語") {
		t.Errorf("a short output is %d bytes that begin with %q", len(got), got[:20])
	}
	for range 400 {
		write(strings.Repeat("日本語\n", 1000))
	}
	write("last\n")
	got := out.String()
	if len(got) > hooks.OutputLimit+100 || !strings.HasPrefix(got, "first\n") || !strings.HasSuffix(got, "\nlast") {
		t.Errorf("kept %d bytes from %q to %q", len(got), got[:20], got[len(got)-20:])
	}
	for line := range strings.SplitSeq(got, "\n") {
		if line != "" && line != "日本語" && line != "first" && line != "last" && !strings.HasSuffix(line, " bytes left out]") {
			t.Errorf("a line is cut: %q", line)
		}
	}
}

func TestTidy(t *testing.T) {
	got, err := hooks.Hooks{hooks.Landing: {{Run: " make check ", Name: " All ", Within: " ./app/ ", Windows: " nmake ", Minutes: 5}, {Run: "a", Within: "."}}}.Tidy()
	want := hooks.Hooks{hooks.Landing: {{Run: "make check", Name: "All", Within: "app", Windows: "nmake", Minutes: 5}, {Run: "a"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v, want %+v", got, err, want)
	}
	// What does not belong to the kind of a hook is left out, wherever it came from.
	got, err = hooks.Hooks{hooks.Done: {
		{Ask: " Look for dead code. ", Model: " opus ", Changes: true, Within: "app", Windows: "nmake"}, {Run: "a", Model: "opus", Changes: true},
	}}.Tidy()
	want = hooks.Hooks{hooks.Done: {{Ask: "Look for dead code.", Model: "opus", Changes: true}, {Run: "a"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%+v, %v, want %+v", got, err, want)
	}
	got, err = hooks.Hooks{hooks.Made: {{Run: "npm ci", Again: []string{" ./web/package-lock.json ", " "}}}}.Tidy()
	if want := []string{"web/package-lock.json"}; err != nil || !slices.Equal(got[hooks.Made][0].Again, want) {
		t.Errorf("runs again for %q, %v, want %q", got[hooks.Made][0].Again, err, want)
	}
	// A review keeps what its method knows, and not a list of reviewers that is the usual one.
	for _, c := range []struct{ typed, want hooks.Hook }{
		{hooks.Hook{Review: hooks.OneReviewer, Reviewers: []string{" "}, All: true, Name: "a", Model: "opus", Rounds: 4}, hooks.Hook{Review: hooks.OneReviewer}},
		{hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"", " opus "}, All: true, Tokens: 9}, hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"", "opus"}, All: true}},
		{hooks.Hook{Review: hooks.Debate, Reviewers: []string{"", ""}, All: true, Rounds: 4, Tokens: 9}, hooks.Hook{Review: hooks.Debate, Reviewers: []string{"", ""}, Rounds: 4, Tokens: 9}},
	} {
		got, err := hooks.Hooks{hooks.Landing: {{Run: "a", Reviewers: []string{"opus"}, All: true, Rounds: 1}, c.typed}}.Tidy()
		if want := (hooks.Hooks{hooks.Landing: {{Run: "a"}, c.want}}); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%+v, %v, want %+v", got, err, want)
		}
	}
	// Nothing is something that a person can choose for a moment.
	if got, err := (hooks.Hooks{hooks.Landing: nil}).Tidy(); err != nil || got[hooks.Landing] == nil {
		t.Errorf("an empty list became %+v, %v", got, err)
	}

	for _, c := range []struct {
		hooks hooks.Hooks
		want  error
		code  string
	}{
		{hooks.Hooks{"someday": {{Run: "a"}}}, hooks.ErrMoment, "hook_moment_unknown"},
		{hooks.Hooks{hooks.Landing: {{Run: "a"}, {Run: "  ", Windows: "b"}}}, hooks.ErrRun, "hook_without_command"},
		{hooks.Hooks{hooks.Done: {{Run: "a", Ask: "b"}}}, hooks.ErrBoth, "hook_command_and_instruction"},
		{hooks.Hooks{hooks.Made: {{Ask: "b"}}}, hooks.ErrAsk, "hook_instruction_too_early"},
		{hooks.Hooks{hooks.Landing: {{Ask: "b", Changes: true}}}, hooks.ErrChanges, "hook_changes_too_late"},
		{hooks.Hooks{hooks.Landing: {{Run: "a", Within: "../other"}}}, hooks.ErrWithin, "hook_outside_repository"},
		{hooks.Hooks{hooks.Landing: {{Run: "a", Within: filepath.ToSlash(t.TempDir())}}}, hooks.ErrWithin, "hook_outside_repository"},
		{hooks.Hooks{hooks.Made: {{Run: "a", Again: []string{"go.sum", "../go.sum"}}}}, hooks.ErrAgain, "hook_file_outside_repository"},
		{hooks.Hooks{hooks.Landing: {{Run: "a", Minutes: 241}}}, hooks.ErrMinutes, "hook_minutes_invalid"},
		{hooks.Hooks{hooks.Landing: {{Run: "a", Variables: "~/a.env"}}}, hooks.ErrEarly, "hook_variables_too_early"},
		{hooks.Hooks{hooks.Landed: {{Run: "a", Variables: "a.env"}}}, hooks.ErrPath, "hook_variables_path_invalid"},
		{hooks.Hooks{hooks.Landing: make([]hooks.Hook, hooks.MostHooks+1)}, hooks.ErrMany, "hooks_too_many"},
		{hooks.Hooks{hooks.Landing: {{Review: "vote"}}}, hooks.ErrMethod, "review_method_unknown"},
		{hooks.Hooks{hooks.Landing: {{Review: hooks.OneReviewer, Ask: "b"}}}, hooks.ErrBoth, "hook_command_and_instruction"},
		{hooks.Hooks{hooks.Done: {{Review: hooks.OneReviewer}}}, hooks.ErrReview, "review_misplaced"},
		{hooks.Hooks{hooks.Landing: {{Review: hooks.OneReviewer}, {Review: hooks.Debate}}}, hooks.ErrReview, "review_misplaced"},
		{hooks.Hooks{hooks.Landing: {{Review: hooks.OneReviewer, Reviewers: []string{"", ""}}}}, hooks.ErrSeats, "reviewers_invalid"},
		{hooks.Hooks{hooks.Landing: {{Review: hooks.Consensus, Reviewers: make([]string, 8)}}}, hooks.ErrSeats, "reviewers_invalid"},
		{hooks.Hooks{hooks.Landing: {{Review: hooks.Debate, Rounds: 21}}}, hooks.ErrRounds, "review_limit_invalid"},
		{hooks.Hooks{hooks.Landing: {{Review: hooks.Debate, Minutes: 241}}}, hooks.ErrMinutes, "hook_minutes_invalid"},
	} {
		_, err := c.hooks.Tidy()
		answer, known := hooks.Failure(err)
		if !errors.Is(err, c.want) || !known || answer.Code() != c.code {
			t.Errorf("%+v: %v, answered with %q, want %q", c.hooks, err, answer.Code(), c.code)
		}
	}
	if _, known := hooks.Failure(errors.New("of another kind")); known {
		t.Error("an error of another kind has an answer")
	}
}

func TestHook_IsKnownByWhatItDoes(t *testing.T) {
	check := hooks.Hook{Run: "make check"}
	if named := (hooks.Hook{Run: "make check", Name: "All", Minutes: 5}); named.Of() != check.Of() {
		t.Error("a name or a limit makes another hook of it")
	}
	if below := (hooks.Hook{Run: "make check", Within: "app"}); below.Of() == check.Of() {
		t.Error("the same command in another folder counts as the same")
	}
	if there := (hooks.Hook{Run: "make check", Variables: "~/live.env"}); there.Of() == check.Of() {
		t.Error("the same command with other variables counts as the same")
	}
	ask := hooks.Hook{Ask: "Look for dead code."}
	for _, other := range []hooks.Hook{{Run: "Look for dead code."}, {Ask: ask.Ask, Changes: true}, {Ask: ask.Ask, Model: "opus"}} {
		if other.Of() == ask.Of() {
			t.Errorf("%+v counts as the same", other)
		}
	}
	// Work that a person has had reviewed in another way is not reviewed again when it lands.
	if one, other := (hooks.Hook{Review: hooks.OneReviewer}), (hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"opus", ""}}); one.Of() != other.Of() || one.Of() == ask.Of() {
		t.Error("a review is told from another one, or not from an instruction")
	}
	for at, want := range map[hooks.Moment]time.Duration{hooks.Made: 15 * time.Minute, hooks.Done: 30 * time.Minute, hooks.Landing: 30 * time.Minute} {
		if got, own := check.Limit(at), (hooks.Hook{Minutes: 5}).Limit(at); got != want || own != 5*time.Minute {
			t.Errorf("at %s the limits are %s and %s", at, got, own)
		}
	}
}

func TestHook_WhatItIsCalled(t *testing.T) {
	long := strings.Repeat("look ", 20)
	for _, c := range []struct {
		hook hooks.Hook
		want string
		kind hooks.Kind
	}{
		{hooks.Hook{Run: "make check"}, "make check", hooks.Command},
		{hooks.Hook{Run: "make check", Name: "All"}, "All", hooks.Command},
		{hooks.Hook{Ask: "Look for dead code.\nAnd for more."}, "Look for dead code.", hooks.Instruction},
		{hooks.Hook{Ask: long, Name: "Look"}, "Look", hooks.Instruction},
		{hooks.Hook{Ask: long}, long[:60] + "…", hooks.Instruction},
		{hooks.Hook{Review: hooks.Consensus}, "Review", hooks.Review},
	} {
		if got, kind := c.hook.Label(), c.hook.Kind(); got != c.want || kind != c.kind {
			t.Errorf("%+v is the %s %q, want the %s %q", c.hook, kind, got, c.kind, c.want)
		}
	}
}

func TestSeats_HowManyReviewersThereAre(t *testing.T) {
	for _, c := range []struct {
		hook hooks.Hook
		want []string
	}{
		{hooks.Hook{Review: hooks.OneReviewer}, []string{""}},
		{hooks.Hook{Review: hooks.OneReviewer, Reviewers: []string{"opus"}}, []string{"opus"}},
		{hooks.Hook{Review: hooks.Consensus}, []string{"", "", ""}},
		{hooks.Hook{Review: hooks.Consensus, Reviewers: []string{"", "opus"}}, []string{"", "opus"}},
		{hooks.Hook{Review: hooks.Debate}, []string{""}},
	} {
		if got := c.hook.Seats(); !slices.Equal(got, c.want) {
			t.Errorf("%+v has the reviewers %q, want %q", c.hook, got, c.want)
		}
	}
}

func TestSeen_TellsWhetherAFileHasChanged(t *testing.T) {
	dir := t.TempDir()
	hook := hooks.Hook{Run: "npm ci", Again: []string{"app/lock", "other"}}
	seen := map[string]string{}
	now := func(when string) {
		t.Helper()
		is, err := hook.Seen(dir)
		if err != nil {
			t.Fatal(err)
		}
		if before, known := seen[is]; known {
			t.Errorf("%s: the same as %s", when, before)
		}
		seen[is] = when
	}
	write := func(name, text string) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(filepath.Join(dir, "app"), 0o755), os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	now("without the files")
	write("app/lock", "")
	now("with an empty one")
	write("app/lock", "1")
	now("with another content")
	first, err := hook.Seen(dir)
	write("beside", "2")
	if again, err2 := hook.Seen(dir); err != nil || err2 != nil || again != first {
		t.Errorf("another file has changed it: %v, %v", err, err2)
	}
	if _, err := (hooks.Hook{Again: []string{"app"}}).Seen(dir); err == nil {
		t.Error("a folder counts as a file")
	}
}
