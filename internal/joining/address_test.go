// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package joining

import "testing"

func TestServerAddress(t *testing.T) {
	for text, want := range map[string]string{
		"https://wallfacer.example.com":      "https://wallfacer.example.com",
		"\thttps://Wallfacer.Example.com/\n": "https://wallfacer.example.com",
		"https://wallfacer.example.com:443":  "https://wallfacer.example.com",
		"https://wallfacer.example.com:8443": "https://wallfacer.example.com:8443",
		"http://localhost:8080":              "http://localhost:8080",
		"http://10.0.0.5:80":                 "http://10.0.0.5",
		"http://[::1]:8080":                  "http://[::1]:8080",
	} {
		if got, err := ServerAddress(text); err != nil || got != want {
			t.Errorf("%q is %q, %v; want %q", text, got, err, want)
		}
	}
	for _, text := range []string{
		"", "wallfacer.example.com", "localhost:8080", "ftp://example.com", "https://", "https://:8080", "https://example.com/wallfacer",
		"https://me:secret@example.com", "https://example.com?a=b", "https://example.com#a", "https://exa mple.com",
	} {
		if got, err := ServerAddress(text); err == nil {
			t.Errorf("%q is taken for the server %s", text, got)
		}
	}
}
