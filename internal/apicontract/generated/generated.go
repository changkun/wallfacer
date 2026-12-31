// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package generated makes the files that say to others what the HTTP API is: the list of all
// routes, and the types of the console. make api-contract writes them.
package generated

import (
	"fmt"
	"strings"

	"latere.ai/x/wallfacer/internal/apicontract"
	"latere.ai/x/wallfacer/internal/apicontract/routetypes"
	"latere.ai/x/wallfacer/internal/apicontract/tstypes"
)

// Files returns the content of each file by its path from root, the folder of the module.
func Files(root string) (map[string][]byte, error) {
	contract, err := apicontract.GenerateContractJSON()
	if err != nil {
		return nil, fmt.Errorf("write the list of routes: %w", err)
	}
	routes, err := routes(root)
	if err != nil {
		return nil, err
	}
	types, calls, err := tstypes.Generate(root, routes)
	if err != nil {
		return nil, err
	}
	return map[string][]byte{
		"docs/internals/api-contract.json": contract,
		"frontend/src/api/types.gen.ts":    types,
		"frontend/src/api/routes.gen.ts":   calls,
	}, nil
}

// routes returns those that a client asks for, with what each takes and gives.
func routes(root string) ([]tstypes.Route, error) {
	read, err := routetypes.Read(root, "internal/edge", "internal/server")
	if err != nil {
		return nil, err
	}
	on := map[apicontract.Place]map[string]routetypes.Route{apicontract.Computer: read[0], apicontract.Server: read[1]}
	var all []tstypes.Route
	for _, r := range apicontract.Routes {
		if !r.ForClients() {
			continue
		}
		of, ok := on[r.On][r.Name]
		if !ok {
			return nil, fmt.Errorf("route %s has no handler on the %s", r.Name, r.On)
		}
		call := r.Method + " " + strings.TrimPrefix(r.Pattern, apicontract.InWorkspace)
		all = append(all, tstypes.Route{Call: call, Doc: r.Description, Route: of})
	}
	return all, nil
}
