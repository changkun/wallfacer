// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package cli

import (
	"strings"
)

// docAssetContentType maps a docs asset path to its image content type, or ""
// if the extension is not an embeddable doc image. The whitelist doubles as an
// access guard: only image files under docs/ are reachable via the asset route,
// never markdown or other embedded content.
func docAssetContentType(p string) string {
	switch {
	case strings.HasSuffix(p, ".png"):
		return "image/png"
	case strings.HasSuffix(p, ".jpg"), strings.HasSuffix(p, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(p, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(p, ".webp"):
		return "image/webp"
	case strings.HasSuffix(p, ".gif"):
		return "image/gif"
	default:
		return ""
	}
}
