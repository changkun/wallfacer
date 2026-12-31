// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package edge

import "testing"

func TestDefaultRedirectURL(t *testing.T) {
	cases := map[string]string{
		":8080":                 "http://localhost:8080/callback",
		"127.0.0.1:9000":        "http://localhost:9000/callback",
		"0.0.0.0:8080":          "http://localhost:8080/callback",
		"localhost:3000":        "http://localhost:3000/callback",
		"board.example.com:443": "https://board.example.com:443/callback",
		"[2001:db8::1]:80":      "https://[2001:db8::1]:80/callback",
	}
	for addr, want := range cases {
		if got := defaultRedirectURL(addr); got != want {
			t.Errorf("defaultRedirectURL(%q) = %q, want %q", addr, got, want)
		}
	}
}

// TestRedirectPortMismatch pins the decision behind the redirect sign-in gate:
// a redirect URL can receive the callback only when it names the port the
// listener is bound to.
func TestRedirectPortMismatch(t *testing.T) {
	cases := []struct {
		name        string
		redirectURL string
		boundPort   int
		mismatch    bool
	}{
		{"requested port bound", "http://localhost:8080/callback", 8080, false},
		{"tls host on its port", "https://board.example.com:443/callback", 443, false},
		{"fallback port", "http://localhost:8080/callback", 53211, true},
		{"port zero requested", "http://localhost:0/callback", 53211, true},
		{"no port in the URL", "http://localhost/callback", 8080, true},
		{"unparsable URL", "http://local host:8080/callback", 8080, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reason := redirectPortMismatch(tc.redirectURL, tc.boundPort)
			if got := reason != ""; got != tc.mismatch {
				t.Errorf("redirectPortMismatch(%q, %d) = %q, want a mismatch: %v", tc.redirectURL, tc.boundPort, reason, tc.mismatch)
			}
		})
	}
}
