// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package review

import (
	"cmp"
	"encoding/json/jsontext"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/hooks"
)

// form is the answer that a reviewer is asked for.
type form struct {
	Requirements []struct {
		Number int    `json:"number"`
		Met    bool   `json:"met"`
		Why    string `json:"why"`
	} `json:"requirements"`
	Faults []struct {
		File string `json:"file"`
		Line int    `json:"line"`
		Says string `json:"says"`
	} `json:"faults"`
	Verdict string `json:"verdict"`
}

// read returns the vote in an answer. Whoever names a fault or a requirement that is not met has
// not passed the work, whatever the verdict is. An answer that has not the form counts by its
// last line, and one without a verdict there is none.
func read(text string, requirements []string) Vote {
	answer, ok := formIn(text)
	if !ok {
		how, said := Line(text)
		if !said {
			how = hooks.Impossible
		}
		return Vote{Outcome: how, Says: cmp.Or(sentence(verdictLine.ReplaceAllString(text, "")), "It gave no reason.")}
	}
	v := Vote{Outcome: hooks.Passed}
	if how, _ := Line(answer.Verdict); how != hooks.Passed {
		v.Outcome = hooks.Failed
	}
	for _, r := range answer.Requirements {
		if r.Number < 1 || r.Number > len(requirements) {
			continue
		}
		checked := Requirement{Says: requirements[r.Number-1], Met: r.Met}
		if !r.Met {
			checked.Why, v.Outcome = sentence(r.Why), hooks.Failed
		}
		v.Requirements = append(v.Requirements, checked)
	}
	for _, f := range answer.Faults[:min(len(answer.Faults), mostFaults)] {
		if says := sentence(f.Says); says != "" {
			v.Faults, v.Outcome = append(v.Faults, Fault{File: file(f.File), Line: max(0, f.Line), Says: says}), hooks.Failed
		}
	}
	if v.Outcome == hooks.Failed && len(v.Faults) == 0 && v.met() == len(v.Requirements) {
		v.Says = "It gave no reason."
	}
	return v
}

// formIn finds the form in an answer. An agent that has worked for a while likes to talk before
// and after it.
func formIn(text string) (form, bool) {
	end := strings.LastIndexByte(text, '}') + 1
	for at := 0; at < end; at++ {
		next := strings.IndexByte(text[at:end], '{')
		if next < 0 {
			break
		}
		at += next
		object := text[at:end]
		if value, err := jsontext.NewDecoder(strings.NewReader(object)).ReadValue(); err == nil {
			object = string(value)
		}
		if answer, err := ask.Decode[form](object); err == nil && answer.Verdict != "" {
			return answer, true
		}
	}
	return form{}, false
}

func (v Vote) met() (n int) {
	for _, r := range v.Requirements {
		if r.Met {
			n++
		}
	}
	return n
}

// file returns a path as the changes of a task name it.
func file(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	return path.Clean(strings.ReplaceAll(name, `\`, "/"))
}

// verdictLine matches the verdict that an agent is asked for: a line whose last sentence is the
// word. "Result: **PASS**" is one; "not PASS", "BYPASS" and the "--- PASS: TestX" of a log are
// none.
var verdictLine = regexp.MustCompile(`(?im)(?:^|[.!?:])[^\w\n]*(PASS|PASSED|FAIL|FAILED)[^\w\n]*$`)

// Line returns whether work passes by the last line of an answer that says so, because an answer
// may quote others before it. It is false when there is none.
func Line(answer string) (how hooks.Outcome, said bool) {
	lines := verdictLine.FindAllStringSubmatch(answer, -1)
	if len(lines) == 0 {
		return "", false
	}
	if strings.EqualFold(lines[len(lines)-1][1][:4], "pass") {
		return hooks.Passed, true
	}
	return hooks.Failed, true
}

// longestSentence is how much is kept of what is asked for as one sentence, in characters.
const longestSentence = 400

// sentence returns what an agent has written as a sentence for a person: in one line, with a
// capital at the beginning and an end.
func sentence(text string) string {
	text = sanitize.Truncate(strings.Join(strings.Fields(text), " "), longestSentence)
	if text == "" {
		return ""
	}
	first, size := utf8.DecodeRuneInString(text)
	word, _, _ := strings.Cut(text, " ")
	if plain := strings.TrimRight(word, ",:"); strings.ToLower(plain) == plain && !strings.ContainsAny(plain, "._()/:") {
		text = string(unicode.ToUpper(first)) + text[size:] // and not a name in the code
	}
	if !strings.ContainsAny(text[len(text)-1:], ".!?`)") && !strings.HasSuffix(text, "…") {
		text += "."
	}
	return text
}
