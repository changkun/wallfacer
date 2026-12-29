// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package release

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
)

// A Version is a tag that names a version: three numbers with an optional word
// before or after them, such as v1.2.3, release-1.2.3 or 1.2.3-rc.1.
type Version struct {
	Prefix              string
	Major, Minor, Patch int
	Suffix              string
}

var versionForm = regexp.MustCompile(`^(|.*[^\d.]\.?)(\d+)\.(\d+)\.(\d+)(|[-+.][0-9A-Za-z.+-]+)$`)

// ParseVersion reads a tag. It reports false for a tag that names no version.
func ParseVersion(tag string) (Version, bool) {
	m := versionForm.FindStringSubmatch(tag)
	if m == nil {
		return Version{}, false
	}
	v := Version{Prefix: m[1], Suffix: m[5]}
	for i, n := range []*int{&v.Major, &v.Minor, &v.Patch} {
		number, err := strconv.Atoi(m[i+2])
		if err != nil {
			return Version{}, false
		}
		*n = number
	}
	return v, true
}

func (v Version) String() string {
	return fmt.Sprintf("%s%d.%d.%d%s", v.Prefix, v.Major, v.Minor, v.Patch, v.Suffix)
}

// Next returns the versions that can follow v: with the last number raised, the
// middle one, and the first one.
func (v Version) Next() []Version {
	return []Version{
		{Prefix: v.Prefix, Major: v.Major, Minor: v.Minor, Patch: v.Patch + 1},
		{Prefix: v.Prefix, Major: v.Major, Minor: v.Minor + 1},
		{Prefix: v.Prefix, Major: v.Major + 1},
	}
}

// After returns the version that follows v by what came since: with the first number raised when
// others have to follow it, the middle one for a feature, and the last one for everything else.
// While the first number is 0, the middle one stands for what others have to follow as well.
func (v Version) After(breaks, isNew bool) Version {
	next := v.Next()
	switch {
	case breaks && v.Major > 0:
		return next[2]
	case breaks || isNew:
		return next[1]
	}
	return next[0]
}

func compare(a, b Version) int {
	return cmp.Or(cmp.Compare(a.Major, b.Major), cmp.Compare(a.Minor, b.Minor), cmp.Compare(a.Patch, b.Patch))
}
