// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package evidence_test

import (
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/evidence"
)

const png = "\x89PNG\r\n\x1a\n and the rest"

// read reads what an agent has handed in beside a few files.
func read(t *testing.T, content string, given ...string) evidence.Handed {
	t.Helper()
	files := map[string]string{"dark.png": png, "notes.png": "no picture", "large.png": png + strings.Repeat("x", evidence.MostPicture)}
	handed, err := evidence.Read([]byte(content), given, func(name string) ([]byte, error) {
		if name == "locked.png" {
			return nil, errors.New("not yours")
		}
		if content, ok := files[name]; ok {
			return []byte(content), nil
		}
		return nil, fs.ErrNotExist
	})
	if err != nil {
		t.Fatal(err)
	}
	return handed
}

func TestRead(t *testing.T) {
	t.Parallel()
	handed := read(t, "```json\n"+`{"requirements": [
		{"says": "The theme\n stays", "by": "picture", "file": "dark.png", "run": "ignored"},
		{"given": 2, "says": "in other words", "by": "Test", "run": "go test", "before": "FAIL", "after": "\u001b[32mok\u001b[0m"},
		{"says": "It is fast", "by": "output", "run": "time it", "after": "1 s", "before": "ignored"},
		{"given": 7, "says": "There is a bank", "by": "none", "why": "No account."}
	]}`+"\n```", "It is blue", "It holds")
	if len(handed.Entries) != 5 {
		t.Fatalf("read %+v", handed.Entries)
	}
	picture := handed.Entries[2].File
	want := []evidence.Entry{
		{Given: 1, Says: "It is blue", By: evidence.None},
		{Given: 2, Says: "It holds", By: evidence.Test, Run: "go test", Before: "FAIL", After: "ok"},
		{Says: "The theme stays", By: evidence.Picture, File: picture},
		{Says: "It is fast", By: evidence.Output, Run: "time it", After: "1 s"},
		{Says: "There is a bank", By: evidence.None, Why: "No account."},
	}
	if !slices.Equal(handed.Entries, want) {
		t.Errorf("read %+v, want %+v", handed.Entries, want)
	}
	if !strings.HasSuffix(picture, ".png") || string(handed.Pictures[picture]) != png {
		t.Errorf("the picture %q is not among %d", picture, len(handed.Pictures))
	}
	if want := []string{"1. It is blue: It has no entry."}; !slices.Equal(handed.Missing, want) {
		t.Errorf("missing %q, want %q", handed.Missing, want)
	}
	if got, want := evidence.CountOf(handed.Entries), (evidence.Count{Shown: 3, NotChecked: 2}); got != want {
		t.Errorf("counted %+v, want %+v", got, want)
	}
}

// TestRead_WhatIsNotShownIsNotChecked gives entries that lack what their kind needs.
func TestRead_WhatIsNotShownIsNotChecked(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ name, entry, why, missing string }{
		{"no picture", `"by": "picture"`, "The picture is missing.", "The picture is missing."},
		{"a picture that is not there", `"by": "picture", "file": "light.png"`, "The picture light.png is missing.", "The picture light.png is missing."},
		{"a picture that cannot be read", `"by": "picture", "file": "locked.png"`, "The picture locked.png could not be read.", "The picture locked.png could not be read."},
		{"a picture that is too large", `"by": "picture", "file": "large.png"`, "The picture large.png is larger than 5 MB.", "The picture large.png is larger than 5 MB."},
		{"a file that is no picture", `"by": "picture", "file": "notes.png"`, "notes.png is no PNG, JPEG, WebP or GIF.", "notes.png is no PNG, JPEG, WebP or GIF."},
		{"a test without its end", `"by": "test", "run": "go test"`, "The command or its output is missing.", "The command or its output is missing."},
		{"an output of nothing", `"by": "output", "after": "ok"`, "The command or its output is missing.", "The command or its output is missing."},
		{"a test that fails", `"by": "test", "run": "pytest", "after": "FAILED test_slug.py::test_dots\n===== 1 failed, 3 passed in 0.05s ====="`, "The test fails: 1 failed, 3 passed in 0.05s", "The test fails: 1 failed, 3 passed in 0.05s"},
		{"no reason", `"by": "none"`, "", "It does not say why it was not checked."},
		{"another kind", `"by": "trust"`, "", `There is no "trust" for "by".`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			handed := read(t, `{"requirements": [{"says": "It holds", `+tt.entry+`}]}`)
			if want := []evidence.Entry{{Says: "It holds", By: evidence.None, Why: tt.why}}; !slices.Equal(handed.Entries, want) {
				t.Errorf("read %+v, want %+v", handed.Entries, want)
			}
			if want := []string{"It holds: " + tt.missing}; !slices.Equal(handed.Missing, want) {
				t.Errorf("missing %q, want %q", handed.Missing, want)
			}
		})
	}
}

// TestRead_WhetherATestFails has what programs print that run tests.
func TestRead_WhetherATestFails(t *testing.T) {
	t.Parallel()
	for prints, fails := range map[string]bool{
		"--- FAIL: TestSlug (0.00s)\\n    slug_test.go:9: no": true,
		"FAIL\\tinternal/csv 0.02s":                           true,
		"ok  \\tinternal/csv\\t0.02s":                         false,
		"--- PASS: TestFAIL\\nPASS":                           false,
		"5 failed in":                                         true,
		"3 failed, 21 passed in 0.02s":                        true,
		"20 passed, 1 xfailed in 0.02s":                       false,
		"test_slug.py::test_2_failed PASSED":                  false,
		"===== 1 error in 0.04s =====":                        true,
		"FAILED (failures=1)":                                 true,
		"OK (expected failures=1)":                            false,
		"Tests  1 failed | 609 passed (610)":                  true,
		"✓ shows 3 failed tasks\\nTests  610 passed (610)":    false,
		"Tests: 2 failed, 3 passed, 5 total":                  true,
		"  12 passing\\n  2 failing":                          true,
		"test result: FAILED. 1 passed; 1 failed; 0 ignored":  true,
		"test result: ok. 4 passed; 0 failed; 0 ignored":      false,
		"test t::fails_on_dots ... ok":                        false,
		"5 examples, 2 failures":                              true,
		"5 examples, 0 failures":                              false,
		"Tests run: 5, Failures: 2, Errors: 0":                true,
		"Tests run: 5, Failures: 0, Errors: 0":                false,
		"not ok 2 - dots":                                     true,
		"exit code 0":                                         false,
		"exit code 1":                                         true,
		"make: *** [Makefile:3: test] Error 2":                true,
	} {
		count := evidence.CountOf(read(t, `{"requirements": [{"says": "It holds", "by": "test", "run": "it", "after": "`+prints+`"}]}`).Entries)
		if (count.NotChecked == 1) != fails {
			t.Errorf("a test that prints %q counts as %+v", prints, count)
		}
	}
}

func TestRead_Limits(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a line of the output\\n", 200) + "FAILED at the end"
	handed := read(t, `{"requirements": [{"says": "`+strings.Repeat("long ", 100)+`", "by": "output", "run": "it", "after": "`+long+`"}`+
		strings.Repeat(`, {"says": "more", "by": "none", "why": "too many"}`, 100)+`]}`)
	first := handed.Entries[0]
	if len(first.After) > evidence.MostOutput+4 || !strings.HasPrefix(first.After, "…\na line") || !strings.HasSuffix(first.After, "FAILED at the end") {
		t.Errorf("the output is %d bytes, %.20q … %.20q", len(first.After), first.After, first.After[len(first.After)-20:])
	}
	if n := len([]rune(first.Says)); n != 201 || !strings.HasSuffix(first.Says, "…") {
		t.Errorf("the requirement has %d characters", n)
	}
	if n := len(handed.Entries); n != 40 {
		t.Errorf("kept %d entries, want 40", n)
	}
}

func TestRead_Question(t *testing.T) {
	t.Parallel()
	if handed := read(t, `{"question": " Which color? "}`); handed.Question != "Which color?" || len(handed.Entries) != 0 {
		t.Errorf("read %+v", handed)
	}
	if _, err := evidence.Read([]byte("I have checked it"), nil, nil); err == nil {
		t.Error("a text without JSON was read")
	}
}

// TestFollow checks what is said about an entry that the agent has left as it was.
func TestFollow(t *testing.T) {
	t.Parallel()
	test := evidence.Entry{Says: "It holds", By: evidence.Test, Run: "go test", After: "ok"}
	again, old := test, test
	again.After, old.Old = "ok, again", true
	unchecked := evidence.Entry{Says: "It holds", By: evidence.None}
	given, marked := test, again
	given.Given, marked.Old = 1, true
	for _, tt := range []struct {
		name        string
		before, now evidence.Entry
		changed     bool
		old         bool
	}{
		{"as it was, and so are the files", test, test, false, false},
		{"as it was, on other files", test, test, true, true},
		{"as it was for longer", old, old, false, true},
		{"as it was for longer, on other files", old, old, true, true},
		{"checked again", old, again, true, false},
		{"checked again with the same result", old, test, false, false},
		{"checked again, with the mark left", old, marked, false, false},
		{"not checked at all", unchecked, unchecked, true, false},
		{"under another number", test, given, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			now := []evidence.Entry{tt.now}
			evidence.Follow([]evidence.Entry{tt.before}, now, tt.changed)
			if now[0].Old != tt.old {
				t.Errorf("old is %v, want %v", now[0].Old, tt.old)
			}
		})
	}
}

// TestMark has an agent find in its own file what it has to check again.
func TestMark(t *testing.T) {
	t.Parallel()
	const handed = "```json\n" + `{"requirements": [{"given": 1, "by": "picture", "file": "dark.png"}, {"says": " It is  fast", "by": "output", "run": "time it", "after": "1 s", "old": true}, {"says": "It is small", "by": "output", "run": "du", "after": "1"}]}` + "\n```"
	entries := []evidence.Entry{{Given: 1, Says: "It is dark", By: evidence.Picture, File: "a1b2.png", Old: true}, {Says: "It is fast", By: evidence.Output}, {Says: "It is small", By: evidence.Output, Old: true}}
	marked, err := evidence.Mark([]byte(handed), []string{"It is dark"}, entries)
	if err != nil {
		t.Fatal(err)
	}
	read, err := evidence.Read(marked, []string{"It is dark"}, func(name string) ([]byte, error) {
		if name != "dark.png" {
			t.Errorf("the picture is %q now", name)
		}
		return []byte("GIF89a"), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	old := make([]bool, 0, len(read.Entries))
	for _, e := range read.Entries {
		old = append(old, e.Old)
	}
	if !slices.Equal(old, []bool{true, false, true}) {
		t.Errorf("%v are old in %s", old, marked)
	}
	if got, want := evidence.ToRepeat(read.Entries), []string{"1. It is dark: The files have changed since it was checked.", "It is small: The files have changed since it was checked."}; !slices.Equal(got, want) {
		t.Errorf("the agent is asked for %q, want %q", got, want)
	}
	if got, want := evidence.CountOf(read.Entries), (evidence.Count{Shown: 1, NotChecked: 2}); got != want {
		t.Errorf("counted %+v, want %+v", got, want)
	}
	if _, err := evidence.Mark([]byte("nothing"), nil, entries); err == nil {
		t.Error("a file that nobody can read was marked")
	}
}

// TestCarry changes what a task was given after an agent has shown something.
func TestCarry(t *testing.T) {
	t.Parallel()
	blue := evidence.Entry{Given: 1, Says: "It is blue", By: evidence.Test, Run: "go test", After: "ok"}
	fast := evidence.Entry{Given: 2, Says: "It is fast", By: evidence.Output, Run: "time it", After: "1 s"}
	own := evidence.Entry{Says: "It has a name", By: evidence.None, Why: "No time."}
	moved := fast
	moved.Given = 1
	want := []evidence.Entry{moved, {Given: 2, Says: "It is red", By: evidence.None}, own}
	if got := evidence.Carry([]evidence.Entry{blue, fast, own}, []string{"It is fast", "It is red"}); !slices.Equal(got, want) {
		t.Errorf("carried %+v, want %+v", got, want)
	}
}

// TestWrite has an agent go on with what was stored.
func TestWrite(t *testing.T) {
	t.Parallel()
	entries := []evidence.Entry{{Given: 1, Says: "It is blue", By: evidence.Test, Run: "go test", After: "ok"}, {Says: "It has a name", By: evidence.None, Why: "No time."}}
	content, err := evidence.Write(entries)
	if err != nil {
		t.Fatal(err)
	}
	if handed := read(t, string(content), "It is blue"); !slices.Equal(handed.Entries, entries) || len(handed.Missing) > 0 {
		t.Errorf("read %+v, want %+v", handed.Entries, entries)
	}
}

func TestGiven(t *testing.T) {
	t.Parallel()
	const spec = "# Export\n\nAs a table.\n\n- not one\n\n## Acceptance criteria\n\nAll of these:\n\n" +
		"1. Names with commas\n   stay as they are.\n2. It opens in\nExcel.\n\n```\n- code\n```\n\n### Speed\n\n- [ ] It takes a second.\n\n## Later\n\n- not this\n"
	for _, tt := range []struct {
		name, written, prompt string
		want                  []string
	}{
		{"nothing", "", "Do it", nil},
		{"one for each line", "It is blue\n\nIt is fast\n", "", []string{"It is blue", "It is fast"}},
		{"the entries of a list", "- It is blue\n- It has:\n  - a name\n  - a place\n\n  and a time\n* [x] It is fast", "", []string{"It is blue", "It has: - a name - a place and a time", "It is fast"}},
		{"an earlier version, in sentences", "## What to test\n\nAll unit tests pass. The page loads.\n1) It is blue", "", []string{"All unit tests pass. The page loads.", "It is blue"}},
		{"the list of a spec", "", spec, []string{"Names with commas stay as they are.", "It opens in Excel.", "It takes a second."}},
		{"both, and nothing twice", "It is blue\nIt takes a second.", spec, []string{"It is blue", "It takes a second.", "Names with commas stay as they are.", "It opens in Excel."}},
		{"a spec without a list", "", "# Export\n\n## Acceptance\n\n<!-- How will we know? -->\nAll tests pass.\n", nil},
		{"another heading", "", "## Acceptance of cookies\n\n- not this", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := evidence.Given(tt.written, tt.prompt); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
