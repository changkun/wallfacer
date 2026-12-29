// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package hooks

import (
	"bytes"
	"fmt"
	"strings"
)

// OutputLimit is how much of what a hook prints is kept, in bytes: the beginning, because a
// build names the first thing that is wrong there, and the end, because that is where it says
// what came of it.
const OutputLimit = 1 << 20

// Output keeps what a hook prints. It is for one goroutine at a time.
type Output struct {
	head, tail []byte
	left       int // how much is in neither
}

const half = OutputLimit / 2

func (o *Output) Write(p []byte) (int, error) {
	n := len(p)
	fits := min(half-len(o.head), n)
	o.head = append(o.head, p[:fits]...)
	o.tail = append(o.tail, p[fits:]...)
	if len(o.tail) > 2*half { // not at every write, because it moves all of it
		o.shorten()
	}
	return n, nil
}

func (o *Output) shorten() {
	if more := len(o.tail) - half; more > 0 {
		o.left += more
		o.tail = append(o.tail[:0], o.tail[more:]...)
	}
}

// String returns what is kept, and says where something is left out.
func (o *Output) String() string {
	o.shorten()
	if o.left == 0 {
		return tidyText(o.head, o.tail)
	}
	// Both parts are cut in the middle of a line.
	head, begun := o.head, []byte(nil)
	if at := bytes.LastIndexByte(head, '\n'); at >= 0 {
		head, begun = head[:at+1], head[at+1:]
	}
	tail, rest := o.tail, []byte(nil)
	if at := bytes.IndexByte(tail, '\n'); at >= 0 {
		rest, tail = tail[:at+1], tail[at+1:]
	}
	return tidyText(head, fmt.Appendf(nil, "\n[%d bytes left out]\n\n", o.left+len(begun)+len(rest)), tail)
}

func tidyText(parts ...[]byte) string {
	return strings.TrimSpace(strings.ToValidUTF8(string(bytes.Join(parts, nil)), ""))
}
