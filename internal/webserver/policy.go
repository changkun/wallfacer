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
// text; if it ever lets one through, the browser does not run it.
//
// What is allowed beyond the server itself, and for what:
//   - WebAssembly, which is no way to run text as a script: Excalidraw cuts the
//     fonts of an exported drawing with it, in a worker.
//   - Styles in the page: Mermaid, CodeMirror, the terminal and Excalidraw write
//     their own.
//   - Pictures from other websites: those in a file that is shown, and the
//     portrait of an account. blob: and data: are pictures in a drawing.
//   - The collections of shapes of Excalidraw, from its website.
//   - Frames of other websites: videos and pages that a drawing embeds.
//
// Nothing may show the console in a frame, so that no page can lead a click.
var policy = []string{
	"default-src 'self'",
	"style-src 'self' 'unsafe-inline'",
	"img-src 'self' data: blob: https:",
	"font-src 'self' data:",
	"connect-src 'self' data: blob: https://libraries.excalidraw.com",
	"worker-src 'self' blob:",
	"frame-src 'self' https:",
	"object-src 'none'",
	"base-uri 'none'",
	"form-action 'self'",
	"frame-ancestors 'none'",
}

// script finds the scripts of a page: their attributes and their text.
var script = regexp.MustCompile(`(?is)<script(\s[^>]*)?>(.*?)</script>`)

// policyFor returns the policy of page. A script in the page itself is allowed
// by the hash of its text, so any other that gets into the page is not.
func policyFor(page string) string {
	scripts := "script-src 'self' 'wasm-unsafe-eval'"
	for _, found := range script.FindAllStringSubmatch(page, -1) {
		if text := found[2]; text != "" {
			sum := sha256.Sum256([]byte(text))
			scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		}
	}
	return scripts + "; " + strings.Join(policy, "; ")
}
