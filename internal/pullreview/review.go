// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package pullreview

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"latere.ai/x/wallfacer/internal/ask"
	"latere.ai/x/wallfacer/internal/codebase"
	"latere.ai/x/wallfacer/internal/prompts"
)

const mostFindings = 10

// A Finding is a fault that a change brings.
//
//ts:export ReviewFinding
type Finding struct {
	Path string `json:"path"` // in the repository
	// Line is the number in the file as the change leaves it. It can be one that the change
	// does not show, or 0 when it is about the file.
	Line  int    `json:"line"`
	Title string `json:"title"`
	Text  string `json:"text"` // Markdown
}

// A Report is what the agents say about a pull request.
type Report struct {
	Summary  string    // what it does
	Findings []Finding // the worst first
	// Refuted is how many more there were that the second agent did not find true.
	Refuted int
	// Unchecked is why no second agent has looked at them, or nil.
	Unchecked error
}

type found struct {
	Want     []wish    `json:"want"`
	Summary  string    `json:"summary"`
	Findings []Finding `json:"findings"`
}

func (f found) Wants() []wish { return f.Want }

func complete(f found) error {
	if strings.TrimSpace(f.Summary) == "" {
		return errors.New("the summary is missing")
	}
	for i, one := range f.Findings {
		if one.Path == "" || strings.TrimSpace(one.Title) == "" || strings.TrimSpace(one.Text) == "" {
			return fmt.Errorf("the finding %d has no path, title or text", i+1)
		}
	}
	return nil
}

type checked struct {
	Want     []wish    `json:"want"`
	Verdicts []verdict `json:"verdicts"`
}

type verdict struct {
	Finding int    `json:"finding"` // from 1
	Why     string `json:"why"`     // makes the agent say it before it decides
	Holds   bool   `json:"holds"`
}

func (c checked) Wants() []wish { return c.Want }

// verdictOn returns what is said about a finding. ok is false when nothing is.
func (c checked) verdictOn(finding int) (holds, ok bool) {
	i := slices.IndexFunc(c.Verdicts, func(v verdict) bool { return v.Finding == finding+1 })
	return i >= 0 && c.Verdicts[i].Holds, i >= 0
}

// Read has one agent look for faults in a pull request, and another one check what it found.
// checking is called between the two, and its error ends the reading.
func Read(ctx context.Context, s Subject, finder, checker ask.Agent, checking func() error) (Report, error) {
	r, err := newReader(ctx, s)
	if err != nil {
		return Report{}, err
	}
	said, err := talk[found](ctx, r, finder, prompts.Default.PullReview, complete)
	if err != nil {
		return Report{}, fmt.Errorf("read the pull request: %w", err)
	}
	report := Report{Summary: strings.TrimSpace(said.Summary), Findings: tidy(said.Findings)}
	if len(report.Findings) == 0 {
		return report, nil
	}
	if err := checking(); err != nil {
		return Report{}, err
	}
	verdicts, err := talk[checked](ctx, r, checker, func(d prompts.PullData) string {
		for _, f := range report.Findings {
			d.Findings = append(d.Findings, prompts.PullPart{Name: f.place() + ": " + f.Title, Text: f.Text})
		}
		return prompts.Default.PullCheck(d)
	}, func(c checked) error {
		for i := range report.Findings {
			if _, ok := c.verdictOn(i); !ok {
				return fmt.Errorf("the finding %d has no verdict", i+1)
			}
		}
		return nil
	})
	if err != nil {
		if ctx.Err() != nil {
			return Report{}, err
		}
		report.Unchecked = fmt.Errorf("check the findings: %w", err)
		return report, nil
	}
	return verdicts.on(report), nil
}

func tidy(findings []Finding) []Finding {
	findings = findings[:min(len(findings), mostFindings)]
	for i := range findings {
		f := &findings[i]
		f.Title, f.Text, f.Line = strings.TrimSpace(f.Title), strings.TrimSpace(f.Text), max(f.Line, 0)
		if path := codebase.Inside(f.Path); path != "" {
			f.Path = path
		}
	}
	return findings
}

func (f Finding) place() string {
	if f.Line == 0 {
		return f.Path
	}
	return fmt.Sprintf("%s:%d", f.Path, f.Line)
}

// on leaves those findings in a report that stand.
func (c checked) on(r Report) Report {
	stand := []Finding{}
	for i, f := range r.Findings {
		if holds, _ := c.verdictOn(i); holds {
			stand = append(stand, f)
		} else {
			r.Refuted++
		}
	}
	r.Findings = stand
	return r
}
