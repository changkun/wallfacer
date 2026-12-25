// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package apicontract lists every route of the API: [Routes].
//
// The server registers a handler for each of them, and make api-contract writes
// docs/internals/api-contract.json and the TypeScript types of the frontend from
// the same list. A new route is added here first, then in the table endpoints of
// [latere.ai/x/wallfacer/internal/edge]. A test there fails for a route without a
// handler, and one here for generated files that are out of date.
package apicontract
