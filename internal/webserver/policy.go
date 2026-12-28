// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package webserver

import (
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strings"
)

// policy is the Content-Security-Policy of every page, without the scripts that
// stand in the page itself. The pages show what agents wrote, and the console
// can start programs on this machine. The rendering keeps scripts out of that
// text; if it ever lets one through, the browser does not run it. A library that
// needs code of its own making, as Excalidraw does to cut the fonts of an
// exported drawing, gets it in a worker, whose file has no policy.
//
// What is allowed beyond the server itself, and for what:
//   - Styles in the page: Mermaid, CodeMirror, the terminal and Excalidraw write
//     their own.
//   - Pictures from other websites: those in a file that is shown, and the
//     portrait of an account. blob: and data: are pictures in a drawing. A
//     diagram that somebody wrote in a message is in a frame of the console
//     that forbids them; see frontend/src/ui/diagram/frames.ts.
//   - Frames of other websites: videos and pages that a drawing embeds.
//   - Frames of this computer: the app of a task that is tried out. It has a port of its
//     own, so its scripts reach neither the console nor what the server answers.
//
// Nothing may show the console in a frame, so that no page can lead a click.
const policy = "default-src 'self'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob: https:; " +
	"frame-src 'self' https: http://localhost:*; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// script finds the scripts of a page: their attributes and their text.
var script = regexp.MustCompile(`(?is)<script(\s[^>]*)?>(.*?)</script>`)

// policyFor returns the policy of page. A script in the page itself is allowed
// by the hash of its text, so any other that gets into the page is not.
func policyFor(page string) string {
	var scripts strings.Builder
	scripts.WriteString("script-src 'self'")
	for _, found := range script.FindAllStringSubmatch(page, -1) {
		if text := found[2]; text != "" {
			sum := sha256.Sum256([]byte(text))
			scripts.WriteString(" 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'")
		}
	}
	return scripts.String() + "; " + policy
}
