// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package headline_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"latere.ai/x/wallfacer/internal/pkg/headline"
)

func TestTitle(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"": "", "\n\n```sh\nls\n```\n": "",
		"Login page": "Login page",
		"A --help flag. Keep it short, under 20 lines.":                 "A --help flag",
		"Can we have a dark mode? It hurts my eyes.":                    "Can we have a dark mode?",
		"# Checkout\n\nCustomers pay twice.":                            "Checkout",
		"\n- [ ] **Fix** the `login` of [the app](https://a.b/c). Now.": "Fix the login of the app",
		"Support formats, e.g. PDF and PNG. More later.":                "Support formats, e.g. PDF and PNG",
		"Unterstütze z. B. Größen in cm. Danke!":                        "Unterstütze z. B. Größen in cm",
		"深色模式。跟随系统设置。":                                                  "深色模式",
		"First line\nand a second one":                                  "First line",
		"<!-- a note -->\n| a | b |\nWords.":                            "Words",
		"Repair main.go. Then test it.":                                 "Repair main.go",
		"Make *this* faster in *.md and 2*3*4. Now.":                    "Make this faster in *.md and 2*3*4",
		"Version 1.5 of the reader.":                                    "Version 1.5 of the reader",
	} {
		if got := headline.Title(text); got != want {
			t.Errorf("Title(%q) = %q, want %q", text, got, want)
		}
	}
}

// TestTitle_Long cuts a long sentence after a word, and one without spaces after a letter.
func TestTitle_Long(t *testing.T) {
	t.Parallel()
	const most = 72
	got := headline.Title("I want the settings to follow the system and to be switched by hand as well, for each window alone")
	if want := "I want the settings to follow the system and to be switched by hand as…"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, text := range []string{strings.Repeat("word ", 40), strings.Repeat("字", 200), strings.Repeat("x", 200)} {
		if n := utf8.RuneCountInString(headline.Title(text)); n > most || n < most/2 {
			t.Errorf("Title(%.12q…) has %d letters, want at most %d", text, n, most)
		}
	}
}

func TestName(t *testing.T) {
	for _, tt := range []struct{ title, text, want string }{
		{"Parser", "Write a parser.", "Parser"},
		{"", "## Write a parser", "Write a parser"},
		{"", "| a | b |\n| - | - |", "| a | b |"},
		{"", " \n", ""},
	} {
		if got := headline.Name(tt.title, tt.text); got != tt.want {
			t.Errorf("Name(%q, %q) = %q, want %q", tt.title, tt.text, got, tt.want)
		}
	}
}

func TestSentence(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]string{
		"": "", "## Heading\n\nBody **sentence**. Extra.": "Body **sentence**.",
		"First sentence. Second one.": "First sentence.", "Question? Not this.": "Question?",
		"```\ncode block\n```\nProse sentence. Rest.": "Prose sentence.",
		"<!-- comment -->\nReal prose here.":          "Real prose here.",
		"No terminator but just text":                 "No terminator but just text",
	} {
		if got := headline.Sentence(text); got != want {
			t.Errorf("Sentence(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestFileName(t *testing.T) {
	t.Parallel()
	for title, want := range map[string]string{
		"Auth Refactor": "auth-refactor", "Hello, World!": "hello-world", "  around  ": "around",
		"snake_case_too": "snake-case-too", "numbers 123 and 456": "numbers-123-and-456",
		"!!! only punctuation ???": "only-punctuation", "": "", "!!!???": "",
		"Größere Schrift": "größere-schrift", "深色模式": "深色模式", "../../etc/passwd": "etc-passwd",
		"one two three four five six seven eight nine ten eleven twelve": "one-two-three-four-five-six-seven-eight-nine-ten",
		strings.Repeat("x", 100): strings.Repeat("x", 48),
	} {
		if got := headline.FileName(title); got != want {
			t.Errorf("FileName(%q) = %q, want %q", title, got, want)
		}
	}
}
