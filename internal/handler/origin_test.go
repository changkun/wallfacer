// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import "testing"

// TestSameHostOrigin pins the origin policy: same host:port, or loopback
// aliases on the same port, and nothing else.
func TestSameHostOrigin(t *testing.T) {
	t.Parallel()
	cases := []struct {
		origin, host string
		want         bool
	}{
		{"", "localhost:8080", true},
		{"http://localhost:8080", "localhost:8080", true},
		{"http://LOCALHOST:8080", "localhost:8080", true},
		{"http://127.0.0.1:8080", "localhost:8080", true},
		{"http://[::1]:8080", "127.0.0.1:8080", true},
		{"http://localhost:8080", "[::1]:8080", true},
		{"https://wf.example.com", "wf.example.com", true},
		{"http://localhost", "localhost:80", true},
		{"http://localhost:9090", "localhost:8080", false},
		{"http://evil.example", "localhost:8080", false},
		{"http://evil.example:8080", "localhost:8080", false},
		{"http://localhost:8080", "192.168.1.5:8080", false},
		{"http://192.168.1.5:8080", "localhost:8080", false},
		{"null", "localhost:8080", false},
		{"://bad", "localhost:8080", false},
	}
	for _, tc := range cases {
		if got := sameHostOrigin(tc.origin, tc.host); got != tc.want {
			t.Errorf("sameHostOrigin(%q, %q) = %v, want %v", tc.origin, tc.host, got, tc.want)
		}
	}
}
