// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package server

import (
	"net/http"
	"net/url"
	"path"
	"strings"

	"latere.ai/x/pkg/otel"
)

// secretAddresses are what stands before a secret in an address: that of an invitation, which
// lets in whoever has it, and the code of a computer that asks to join. The operator can send
// traces and logs to a place that more people read than may use these.
var secretAddresses = []string{"/invite/", "/api/invitations/", "/api/connect/"}

// secretAddress returns which of them the address of r begins with, or "". One with a slash too
// many is sent on to the right one, and has the secret as well.
func secretAddress(r *http.Request) string {
	asked := path.Clean(r.URL.Path)
	for _, address := range secretAddresses {
		if strings.HasPrefix(asked, address) {
			return address
		}
	}
	return ""
}

// withoutSecret returns r with an address that can be in a log. The values in its path stay.
func withoutSecret(r *http.Request) *http.Request {
	address := secretAddress(r)
	if address == "" {
		return r
	}
	r = r.WithContext(r.Context())
	r.URL = &url.URL{Path: address + "..."}
	return r
}

// traced adds spans, metrics and the header X-Trace-Id. A request for an address with a secret
// has none of them, because a span has the whole address.
func traced(h http.Handler) http.Handler {
	return otel.Handler(h, "wallfacer-web", otel.WithSkip(func(r *http.Request) bool { return secretAddress(r) != "" }))
}
