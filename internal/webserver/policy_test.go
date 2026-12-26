// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package webserver

import (
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

// TestPolicy_AllowsTheScriptsOfThePageOnly holds that a page comes with a
// policy that names its own scripts, those in the page by their hash, and that
// no other text runs as a script.
func TestPolicy_AllowsTheScriptsOfThePageOnly(t *testing.T) {
	const (
		page = "<!doctype html><head><script>\n  boot()\n</script><script type=\"module\" src=\"/assets/app.js\"></script></head>" +
			"<body><SCRIPT id=\"data\">more()</SCRIPT></body>"
		boot = "'sha256-DfLRn9JV9ClbJp2n5/IYCUOpB1lS6WQAkhExW1BMlxk='"
		told = "'sha256-xvDgwwz6oeIv2cG2Ay+aEx7TGcl2cDHkvmB3r4GcWqA='" // its settings
		more = "'sha256-tQCBHdhZF+YZA1SfmY9EcKxkOEB4SQok5ogPYW6m+QI='"
	)
	mux := http.NewServeMux()
	if err := Mount(mux, fstest.MapFS{"frontend/dist/index.html": {Data: []byte(page)}}, noSettings); err != nil {
		t.Fatal(err)
	}
	answer := get(mux, "/board")
	scripts, _, _ := strings.Cut(answer.Header().Get("Content-Security-Policy"), ";")
	if want := "script-src 'self' " + boot + " " + told + " " + more; scripts != want {
		t.Errorf("scripts = %s\nwant      %s", scripts, want)
	}
	// The app of a task is shown in a frame, from this computer only.
	if got := answer.Header().Get("Content-Security-Policy"); !strings.Contains(got, "; frame-src 'self' https: http://localhost:*;") {
		t.Errorf("policy = %s", got)
	}
	if got := answer.Header().Get("Referrer-Policy"); got != "same-origin" {
		t.Errorf("Referrer-Policy = %q, want same-origin", got)
	}
}
