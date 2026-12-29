// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package generated makes the files that say to others what the HTTP API is: the list of all
// routes, and the types of the console. make api-contract writes them.
package generated

import (
	"cmp"
	"fmt"
	"slices"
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

// routes returns the routes of the server on a person's computer, and after them those that
// only the server for several people has.
func routes(root string) ([]tstypes.Route, error) {
	read, err := routetypes.Read(root, "internal/edge", "internal/server")
	if err != nil {
		return nil, err
	}
	ofEdge, ofServer := read[0], read[1]
	var all []tstypes.Route
	known := map[string]bool{}
	for _, r := range apicontract.Routes {
		of, ok := ofEdge[r.Name]
		if !ok {
			return nil, fmt.Errorf("route %s has no handler in internal/edge", r.Name)
		}
		call := r.Method + " " + strings.TrimPrefix(r.Pattern, apicontract.InWorkspace)
		known[call] = true
		all = append(all, tstypes.Route{Call: call, Doc: r.Description, Route: of})
	}
	for _, r := range serverRoutes(ofServer) {
		if known[r.Call] {
			return nil, fmt.Errorf("both servers have %s, and the console could not tell their answers apart", r.Call)
		}
		all = append(all, r)
	}
	return all, nil
}

// serverRoutes returns the routes of the server for several people that a browser asks for, in
// the order of their addresses. In its tables, those of a shared board stand without the
// organization, because computers have them at another place.
func serverRoutes(found map[string]routetypes.Route) []tstypes.Route {
	var all []tstypes.Route
	for name, r := range found {
		method, path, _ := strings.Cut(name, " ")
		if strings.HasPrefix(path, "/boards") {
			path = "/api/o/{org}" + path
		}
		if strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/api/edge") {
			all = append(all, tstypes.Route{Call: method + " " + path, Route: r})
		}
	}
	slices.SortFunc(all, func(a, b tstypes.Route) int {
		_, pathA, _ := strings.Cut(a.Call, " ")
		_, pathB, _ := strings.Cut(b.Call, " ")
		return cmp.Or(strings.Compare(pathA, pathB), strings.Compare(a.Call, b.Call))
	})
	return all
}
