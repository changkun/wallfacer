// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package jsonopt holds the options this tree passes to encoding/json/v2.
//
// The tree wrote and read JSON with encoding/json before it moved to v2, and
// what it wrote is on disk and on the wire: task and event files under the
// data directory, workspace and session files under ~/.wallfacer, the frames
// of the event streams, and the bodies the web app parses. v2 changes several
// defaults those bytes depend on. Write and Read name the v1 behaviour for
// each default that can be named from v2, so a file written before the move
// and one written after hold the same bytes, and input v1 accepted is still
// accepted.
//
// Every Marshal and Unmarshal call in the tree passes one of the two. A call
// with no option takes the v2 defaults, which differ silently: [] where a
// stored file holds null, map keys in no fixed order, a name matched by exact
// case only.
//
// Two v1 behaviours have no v2 option and are held by the struct tags
// instead:
//
//   - omitempty. v1 omitted a field whose Go value was zero or empty; v2 omits
//     one whose encoding is null, "", {} or []. The two agree for a string, a
//     slice and a map. A bool, a number, a pointer and a raw JSON value carry
//     omitzero, which omits the Go zero value as v1's omitempty did: under
//     v2's omitempty a false or a 0 would be written, and a pointer to an
//     empty string or a raw {} would be dropped.
//     A *time.Time keeps omitempty: omitzero asks the time's own IsZero and
//     would drop a pointer to the zero time, which v1 wrote.
//   - null into a value that is not a pointer, map, slice or interface. v1
//     left the value as it was; v2 sets it to zero.
package jsonopt

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

// Write is how the tree marshals. Each option restores what encoding/json
// wrote:
//
//   - a nil slice and a nil map are null, where v2 writes [] and {};
//   - map keys are sorted, where v2 leaves their order to the map;
//   - a string that is not valid UTF-8 is written with U+FFFD in place of each
//     bad byte, where v2 fails the whole value. Agent output and command
//     output are stored as strings and are whatever bytes the process printed;
//   - <, > and & and the line separators U+2028 and U+2029 are escaped, so the
//     bytes are the same and a value placed in a page cannot close a script
//     element.
var Write = json.JoinOptions(
	json.Deterministic(true),
	json.FormatNilSliceAsNull(true),
	json.FormatNilMapAsNull(true),
	jsontext.AllowInvalidUTF8(true),
	jsontext.EscapeForHTML(true),
	jsontext.EscapeForJS(true),
)

// Answer is Write for what the server answers and streams: a nil slice is [] and a nil map is {}.
// A client then has no list that is null. What is unknown is a pointer or left out.
var Answer = json.JoinOptions(Write, json.FormatNilSliceAsNull(false), json.FormatNilMapAsNull(false))

// Read is how the tree unmarshals. Each option keeps input encoding/json
// accepted:
//
//   - an object name matches a field whatever its letter case, where v2
//     matches the exact name;
//   - an object that repeats a name is read, the last value winning, where v2
//     rejects it;
//   - a string that is not valid UTF-8 is read with U+FFFD in place of each
//     bad byte, where v2 rejects it.
//
// The agent CLIs, the files a person may edit by hand and requests from
// clients other than the web app are all read with it.
var Read = json.JoinOptions(
	json.MatchCaseInsensitiveNames(true),
	jsontext.AllowDuplicateNames(true),
	jsontext.AllowInvalidUTF8(true),
)

// Indent is passed beside Write for JSON a person reads: two spaces a level,
// as json.MarshalIndent(v, "", "  ") wrote it.
var Indent = jsontext.WithIndent("  ")
