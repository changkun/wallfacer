// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package oauth_test

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/oauth"
)

// Every page that is open in the browser can lead it here with words of its own.
func TestCallbackServer_ThePageShowsWhatItWasGivenAsText(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"error", "error_description"} {
		srv, err := oauth.NewCallbackServer(t.Context(), 0, "")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(srv.Close)
		q := url.Values{"error": {"access_denied"}}
		q.Set(field, `<script>alert("x")</script>`)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/?%s", srv.Port(), q.Encode()), nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		page, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(page), "<script>") || !strings.Contains(string(page), "&lt;script&gt;") {
			t.Errorf("%s is part of the page: %s", field, page)
		}
	}
}
