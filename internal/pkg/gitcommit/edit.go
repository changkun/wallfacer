// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitcommit

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// An Edit is a change to files that can be made to any version of them. Whoever has made it to
// the files on disk has [FilesAndEdit] make it to the last commit and to what is staged. The
// commit then holds the edit and nothing else that the user has changed in the same files.
type Edit struct {
	// Paths are the files and directories that the edit looks at or moves.
	Paths []string
	// Moved has the new path of each file that gets one, by the old one.
	Moved map[string]string
	// Texts gets the content of the files, by the old path, and returns the content of those
	// that are different after the edit, by the new path. A file that is not in a version is
	// not in what it gets, and one that is there can differ from the file on disk.
	Texts func(texts map[string]string) map[string]string
}

// entry is what an index has for a file.
type entry struct{ mode, hash string }

// make makes an edit to the files of the index.
func (x index) make(ctx context.Context, e Edit) error {
	if len(e.Paths) == 0 {
		return nil
	}
	entries, err := x.entries(ctx, e.Paths)
	if err != nil {
		return err
	}
	texts, err := x.texts(ctx, entries)
	if err != nil {
		return err
	}
	hashes, err := x.store(ctx, e.Texts(texts))
	if err != nil {
		return err
	}
	// What goes is said before what comes, because a file can come to where another one was.
	var gone, come strings.Builder
	say := func(to *strings.Builder, mode, hash, path string) {
		fmt.Fprintf(to, "%s %s\t%s%s\x00", mode, hash, x.prefix, path)
	}
	for from, to := range e.Moved {
		if old, ok := entries[from]; ok {
			say(&gone, "0", old.hash, from)
			say(&come, old.mode, old.hash, to)
			entries[to] = old
		}
	}
	for path, hash := range hashes {
		say(&come, entries[path].mode, hash, path)
	}
	if gone.Len()+come.Len() == 0 {
		return nil
	}
	_, err = x.git(ctx, gone.String()+come.String(), "update-index", "-z", "--index-info")
	return err
}

// entries returns what the index has at and below the paths, without files in conflict.
func (x index) entries(ctx context.Context, paths []string) (map[string]entry, error) {
	out, err := x.git(ctx, "", append([]string{"ls-files", "--stage", "-z", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	entries := map[string]entry{}
	for line := range strings.SplitSeq(string(out), "\x00") {
		state, path, _ := strings.Cut(line, "\t")
		if f := strings.Fields(state); len(f) == 3 && f[2] == "0" {
			entries[path] = entry{mode: f[0], hash: f[1]}
		}
	}
	return entries, nil
}

// texts returns the content of the entries that are files, and not links or repositories.
func (x index) texts(ctx context.Context, entries map[string]entry) (map[string]string, error) {
	var paths []string
	var hashes strings.Builder
	for path, e := range entries {
		if strings.HasPrefix(e.mode, "100") {
			paths = append(paths, path)
			hashes.WriteString(e.hash + "\n")
		}
	}
	if len(paths) == 0 {
		return nil, nil
	}
	out, err := x.git(ctx, hashes.String(), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	texts := make(map[string]string, len(paths))
	for _, path := range paths { // each is a line that ends in the size, the content and a line break
		head, rest, _ := bytes.Cut(out, []byte("\n"))
		size, err := strconv.Atoi(string(head[bytes.LastIndexByte(head, ' ')+1:]))
		if err != nil || size >= len(rest) {
			return nil, fmt.Errorf("git cat-file: read %s: unexpected %q", path, head)
		}
		texts[path], out = string(rest[:size]), rest[size+1:]
	}
	return texts, nil
}

// store puts texts into the repository, exactly as they are, and returns the hash of each.
func (x index) store(ctx context.Context, texts map[string]string) (map[string]string, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	dir, err := os.MkdirTemp(filepath.Dir(x.file), "texts-") // removed with the index
	if err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(texts))
	var files strings.Builder
	for path, text := range texts {
		file := filepath.Join(dir, strconv.Itoa(len(paths)))
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			return nil, err
		}
		paths = append(paths, path)
		files.WriteString(file + "\n")
	}
	out, err := x.git(ctx, files.String(), "hash-object", "-w", "--no-filters", "--stdin-paths")
	if err != nil {
		return nil, err
	}
	hashes := make(map[string]string, len(paths))
	for i, hash := range strings.Fields(string(out)) {
		hashes[paths[i]] = hash
	}
	return hashes, nil
}
