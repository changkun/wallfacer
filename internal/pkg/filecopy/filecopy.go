// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package filecopy copies files and folders.
package filecopy

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"latere.ai/x/pkg/cmdexec"
)

// File makes dst a file with the content of src. One that is there already keeps its mode.
func File(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // it was only read
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

// Folder copies what is in the folder src into the folder dst, which it makes when there is none.
// Links stay links.
func Folder(src, dst string) error {
	if info, err := os.Stat(src); err != nil {
		return err
	} else if !info.IsDir() {
		return fmt.Errorf("%s is no folder", src)
	}
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	// It takes much less time than one file after another, and keeps their times. What it could not
	// do is tried again, which also says why.
	if runtime.GOOS != "windows" && cmdexec.New("cp", "-a", src+"/.", dst).Run() == nil {
		return nil
	}
	return each(src, dst)
}

// each copies one entry of a folder after another.
func each(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		switch {
		case entry.IsDir():
			return os.MkdirAll(to, 0o755)
		case entry.Type()&fs.ModeSymlink != 0:
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(target, to)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		return File(path, to, info.Mode())
	})
}
