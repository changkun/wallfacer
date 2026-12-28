// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package programlogin

import (
	"regexp"
	"strings"
)

// tail keeps the end of what a program says, for the log. exec.Cmd writes to it from one
// goroutine, because it is both outputs, and String is called after that has ended.
type tail struct{ said []byte }

const tailSize = 2000

func (t *tail) Write(p []byte) (int, error) {
	t.said = append(t.said, p...)
	if over := len(t.said) - tailSize; over > 0 {
		t.said = t.said[over:]
	}
	return len(p), nil
}

// addresses can have a code that signs in.
var addresses = regexp.MustCompile(`https?://\S+`)

func (t *tail) String() string {
	return strings.TrimSpace(addresses.ReplaceAllString(string(t.said), "(an address)"))
}
