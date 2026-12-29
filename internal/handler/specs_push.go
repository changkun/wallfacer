// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package handler

import (
	"context"
	"log/slog"

	"latere.ai/x/pkg/cmdexec"
	"latere.ai/x/pkg/gitutil"

	"latere.ai/x/wallfacer/internal/pkg/gitbranch"
	"latere.ai/x/wallfacer/internal/pkg/gitremote"
)

// pushBranch pushes the branch that a folder has checked out, once: what others do
// not get now goes along with the next work that lands. Where work goes through
// pull requests nothing is pushed past them.
func pushBranch(ctx context.Context, folder string) {
	branch, err := cmdexec.Git(folder, "branch", "--show-current").WithContext(ctx).Output()
	if err != nil || branch == "" || !gitutil.HasOriginRemote(folder) {
		return
	}
	if err := gitremote.Push(ctx, folder, "HEAD:refs/heads/"+gitbranch.Upstream(ctx, folder, branch)); err != nil {
		slog.Warn("the specs of a chat are not pushed", "folder", folder, "err", err)
	}
}
