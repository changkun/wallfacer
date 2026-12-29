// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitpatch

import (
	"context"
	"fmt"
	"os/exec"
	"strings"

	"latere.ai/x/pkg/cmdexec"
)

// Most is how many bytes of a change are read. Nobody reads more, and a browser that shows
// more stands still.
const Most = 2 * 1024 * 1024

// Read runs "git diff" or "git show" in dir and returns the patch. cut is true when it is
// longer than Most, and then the end is missing.
func Read(ctx context.Context, dir, command string, more ...string) (patch string, cut bool, err error) {
	kept := &beginning{}
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, Args(command, more...)...)...)
	cmd.Stdout = kept
	if err := cmd.Run(); err != nil {
		return "", false, err
	}
	return strings.ToValidUTF8(string(kept.data), "\uFFFD"), kept.cut, nil
}

// EmptyTree names what the first commits of the repository dir are compared with.
func EmptyTree(ctx context.Context, dir string) (string, error) {
	out, err := cmdexec.Git(dir, "hash-object", "-t", "tree", "--stdin").WithContext(ctx).Output()
	if err != nil {
		return "", fmt.Errorf("name the empty tree: %w", err)
	}
	return strings.TrimSpace(out), nil
}

// beginning keeps the first bytes and takes the rest too, so that git can end.
type beginning struct {
	data []byte
	cut  bool
}

func (b *beginning) Write(p []byte) (int, error) {
	n := min(len(p), Most-len(b.data))
	b.data = append(b.data, p[:n]...)
	b.cut = b.cut || n != len(p)
	return len(p), nil
}
