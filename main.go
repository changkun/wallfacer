// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package main

import (
	"embed"
	"os"

	"latere.ai/x/wallfacer/internal/cli"
)

//go:embed all:frontend/dist
var vueDist embed.FS // vueDist holds the built console.

//go:embed docs
var docsFiles embed.FS // docsFiles holds the user-facing documentation served at /docs.

func main() { cli.Main(os.Args[1:], vueDist, docsFiles) }
