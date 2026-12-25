// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package notes keeps what was said in meetings and what a person wrote down, has it
// written up, and remembers what became of it.
//
// Each note is a folder with files that are read without wallfacer:
//
//	data/<data-key>/notes/
//	├── index.md                      all notes, one line for each
//	└── 2026-12-25-weekly-planning/
//	    ├── note.md                   what the person reads and edits, the title first
//	    ├── note.json                 when, who, the event, the proposals
//	    └── transcript.md             who said what
//
// People edit these files with other programs too, so everything is read from them
// when it is asked for. Only index.md is made from the others.
//
// What is in a note was written and said by people who are not known. An agent that
// writes it up gets it as data and has no tools, see [WriteUp].
package notes
