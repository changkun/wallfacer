// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package gitpatch_test

import (
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/pkg/gitpatch"
)

func TestFiles(t *testing.T) {
	files := gitpatch.Files(`commit 1234
    diff of the message

diff --git a/a.go b/a.go
index 1..2 100644
--- a/a.go
+++ b/a.go
@@ -2,3 +2,4 @@ package a
 two
-three
+Three
+and more
 four
@@ -9 +10 @@
--- a line that looks like a head
+++ another one
\ No newline at end of file
diff --git "a/gr\303\266\303\237e.txt" "b/gr\303\266\303\237e.txt"
new file mode 100644
--- /dev/null
+++ "b/gr\303\266\303\237e.txt"
@@ -0,0 +1 @@
+x
diff --git a/old.txt b/new name.txt
similarity index 100%
rename from old.txt
rename to new name.txt
diff --git a/gone.txt b/gone.txt
deleted file mode 100644
--- a/gone.txt
+++ /dev/null
@@ -1 +0,0 @@
-gone
`)
	var got []string
	for _, f := range files {
		got = append(got, f.Path, strings.ReplaceAll(f.Side(true), "\n", "|"), strings.ReplaceAll(f.Side(false), "\n", "|"))
	}
	want := []string{
		"a.go", "|two|three|four|||||-- a line that looks like a head", "|two|Three|and more|four|||||++ another one",
		"größe.txt", "", "x",
		"new name.txt", "", "",
		"gone.txt", "gone", "",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if head := files[1].Head; len(head) != 2 || head[0] != "new file mode 100644" {
		t.Errorf("the head of the new file is %q", head)
	}
	if len(gitpatch.Files("")) != 0 {
		t.Error("an empty patch has files")
	}
}
