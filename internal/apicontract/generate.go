// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package apicontract

import (
	"encoding/json/v2"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// routeJSON is the JSON representation emitted to docs/internals/api-contract.json.
type routeJSON struct {
	On          Place    `json:"on"`
	Method      string   `json:"method"`
	Pattern     string   `json:"pattern"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	KeyInURL    bool     `json:"key_in_url,omitzero"`
	Open        bool     `json:"open,omitzero"`
}

// GenerateContractJSON returns the pretty-printed JSON content for
// docs/internals/api-contract.json. It is deterministic and reflects Routes
// exactly so the staleness test can diff it against the committed file.
func GenerateContractJSON() ([]byte, error) {
	rs := make([]routeJSON, len(Routes))
	for i, r := range Routes {
		rs[i] = routeJSON(r)
	}
	type contract struct {
		GeneratedFrom []string    `json:"generated_from"`
		RouteCount    int         `json:"route_count"`
		Routes        []routeJSON `json:"routes"`
	}
	c := contract{
		GeneratedFrom: []string{"internal/apicontract/routes.go", "internal/apicontract/routes_server.go"},
		RouteCount:    len(Routes),
		Routes:        rs,
	}
	b, err := json.Marshal(c, jsonopt.Write, jsonopt.Indent)
	if err != nil {
		return nil, err
	}
	// Append a trailing newline for POSIX compliance.
	return append(b, '\n'), nil
}
