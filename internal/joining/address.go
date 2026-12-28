// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package joining

import (
	"fmt"
	"net/url"
	"strings"

	"latere.ai/x/wallfacer/internal/pkg/loopback"
)

// ServerAddress reads the address of a server as a person writes it, and returns
// it as a browser names the origin of its pages: https://wallfacer.example.com,
// in small letters, with neither the port that is usual nor a slash at the end.
func ServerAddress(text string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(text))
	if err != nil {
		return "", fmt.Errorf("%q is not the address of a server: %w", text, err)
	}
	if u.Scheme != "https" && u.Scheme != "http" || u.Hostname() == "" || strings.Trim(u.Path, "/") != "" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", fmt.Errorf("%q is not the address of a server, such as https://wallfacer.example.com", text)
	}
	usual := map[string]string{"https": ":443", "http": ":80"}[u.Scheme]
	return u.Scheme + "://" + strings.TrimSuffix(strings.ToLower(u.Host), usual), nil
}

// Exposed reports whether others on the network can read what is sent to an address.
func Exposed(address string) bool {
	u, err := url.Parse(address)
	return err != nil || u.Scheme != "https" && !loopback.Host(u.Hostname())
}
