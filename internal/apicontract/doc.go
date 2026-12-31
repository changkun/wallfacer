// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package apicontract lists every route of the API: [Routes]. Each says which program
// answers it.
//
// That program mounts a handler for each of its routes, and make api-contract writes
// docs/internals/api-contract.json and the TypeScript types of the frontend from the
// same list. A new route is added here first, then in the table endpoints of
// [latere.ai/x/wallfacer/internal/edge] or [latere.ai/x/wallfacer/internal/server].
// Neither starts with a route that has no handler, and a test in generated fails when
// the files are out of date.
package apicontract
