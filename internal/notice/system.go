// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package notice

import (
	"bytes"
	"context"
	"fmt"
	"time"
)

// systemTakes is how long the system may take to show a message.
const systemTakes = 10 * time.Second

// System shows a notice as the other programs of this computer show theirs.
func System(ctx context.Context, n Notice) error {
	ctx, cancel := context.WithTimeout(ctx, systemTakes)
	defer cancel()
	cmd, err := systemCommand(ctx, n)
	if err != nil {
		return err
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s: %w: %s", cmd.Args[0], err, bytes.TrimSpace(out))
	}
	return nil
}
