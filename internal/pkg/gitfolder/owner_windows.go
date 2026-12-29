// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitfolder

import "golang.org/x/sys/windows"

// isOurs reports whether something belongs to the account of this process. What an administrator
// makes can belong to all of them, and git takes that for theirs as well.
func isOurs(path string) bool {
	about, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return false
	}
	owner, _, err := about.Owner()
	if err != nil || owner == nil { // a disk without accounts has none
		return false
	}
	us, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return false
	}
	if owner.Equals(us.User.Sid) {
		return true
	}
	const thisThread = windows.Token(0)
	member, err := thisThread.IsMember(owner)
	return err == nil && member && owner.IsWellKnown(windows.WinBuiltinAdministratorsSid)
}
