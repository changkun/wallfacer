// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package place

import "time"

// TaskFolders are the folders beside the working copies, one in the room of each task.
type TaskFolders interface {
	// Beside returns the folder that is beside the copies of an owner. It need not be there, and goes
	// with the room, see [Copies.Close].
	Beside(owner string) TaskFolder
}

// A TaskFolder is where a task and its agents hand each other files: what the agents are given to read,
// and what they write for others. Nothing in it is part of the work.
//
// A file or folder is named by its path in here, with slashes, as [fs.ValidPath] has it, and "." is the
// folder itself. Agents write in here, and nobody trusts what they write: whatever they have made a link
// of, no method reads, writes or removes anything outside of the folder. [Files] are those of a person,
// whose links are followed.
type TaskFolder interface {
	// Path is the whole path of a file or folder at the place, by which an agent is told of it. It need
	// not be there.
	Path(name string) string

	// Make has folders there, for somebody who writes into them and would not make them. One that is
	// there stays as it is, with what is in it.
	Make(folders ...string) error
	// Write writes files one after the other, each in the place of the one that is there, and makes the
	// folders that they need. Nobody reads a file that is half written. It ends with the first that cannot
	// be written, so one that names others comes after them.
	Write(files ...TaskFile) error
	// TakeFrom moves the files in a folder at the top of a working copy of the same owner into one in
	// here, over those with the same name, and removes that folder from the copy with all else that is in
	// it. Of a link it removes the link alone. Without such a folder it does nothing. copied is where the
	// copy is.
	TakeFrom(copied, folder, into string) error

	// Look says what there is of a file. The error is [fs.ErrNotExist] when nothing has the name, and any
	// other says that this is not known.
	Look(name string) (Found, error)
	// List returns the files in a folder, by name, without links and folders. There are none when there
	// is no folder.
	List(folder string) ([]Found, error)
	// Read returns a file, and no more than its first bytes when it has more than most. The error is
	// [fs.ErrNotExist] when nothing has the name. A link, a folder and a pipe are errors too.
	Read(name string, most int) ([]byte, error)
	// Remove removes a file, or a folder with nothing in it. It is no error when nothing has the name. What
	// somebody has open can stay on Windows, which is an error, and the caller tries again later.
	Remove(name string) error
}

// A TaskFile is a file that is written into a [TaskFolder].
type TaskFile struct {
	Name    string
	Content []byte
}

// Found is a file in a [TaskFolder]. Two that are equal are the same file with the same content, as far
// as can be told without reading it.
type Found struct {
	Name string // in the folder that was listed, or as it was asked for
	Size int64
	At   time.Time // when it was written last, as exactly as the disk has it
}
