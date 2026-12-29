// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package spec

import (
	"strings"
	"testing"
)

func TestWithOutcome_AppendAndReplace(t *testing.T) {
	const spec = "---\ntitle: s\nstatus: testing\n---\n\n# Body\n\nContent.\n"

	// Append when absent.
	text, err := withOutcome(spec, "**Drift: minimal**\n\nLooks good.")
	if err != nil {
		t.Fatalf("append: %v", err)
	}
	s, err := ParseBytes([]byte(text), "s.md")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !strings.Contains(s.Body, "## Outcome") || !strings.Contains(s.Body, "Drift: minimal") {
		t.Fatalf("body missing appended outcome:\n%s", s.Body)
	}
	if !strings.Contains(s.Body, "# Body") {
		t.Errorf("original body content lost:\n%s", s.Body)
	}

	// Replace when present.
	text, err = withOutcome(text, "**Drift: moderate**\n\nOne extra file.")
	if err != nil {
		t.Fatalf("replace: %v", err)
	}
	s2, err := ParseBytes([]byte(text), "s.md")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if strings.Contains(s2.Body, "minimal") {
		t.Errorf("old outcome not replaced:\n%s", s2.Body)
	}
	if !strings.Contains(s2.Body, "moderate") {
		t.Errorf("new outcome missing:\n%s", s2.Body)
	}
	if strings.Count(s2.Body, "## Outcome") != 1 {
		t.Errorf("expected exactly one Outcome section:\n%s", s2.Body)
	}
	// Frontmatter still parses.
	if s2.Status != StatusTesting {
		t.Errorf("status = %q, want testing (frontmatter preserved)", s2.Status)
	}
}
