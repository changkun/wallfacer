// The changes that agents make, written as git would.

/** A new file. */
export function added(path: string, text: string): string {
  const lines = text.replace(/\n$/, '').split('\n');
  return `diff --git a/${path} b/${path}\nnew file mode 100644\nindex 0000000..5d1c4e0\n--- /dev/null\n+++ b/${path}\n@@ -0,0 +1,${lines.length} @@\n${lines.map((line) => `+${line}`).join('\n')}\n`;
}

/** A file that is changed from this line on. Each line of the change has its sign in front, as in a diff. */
export function changed(path: string, line: number, lines: string): string {
  const all = lines.replace(/^\n|\n$/g, '').split('\n').map((one) => one || ' ');
  const count = (sign: string) => all.filter((one) => one[0] !== sign).length;
  return `diff --git a/${path} b/${path}\nindex 1bf8c23..16cf282 100644\n--- a/${path}\n+++ b/${path}\n@@ -${line},${count('+')} +${line},${count('-')} @@\n${all.join('\n')}\n`;
}

/** The changes of single files in a diff, by their paths. */
export function byFile(diff: string): Map<string, string> {
  return new Map(diff.split(/(?=^diff --git )/m).filter(Boolean).map((file) => [/ b\/(\S+)/.exec(file)?.[1] ?? '', file]));
}

/** The diff with these files in place of what it had of them, or beside it. */
export function withFiles(diff: string, ...files: string[]): string {
  const all = byFile(diff);
  for (const [path, file] of byFile(files.join(''))) all.set(path, file);
  return [...all.values()].join('');
}

export function sizeOf(diff: string) {
  const lines = diff.split('\n');
  return { files: byFile(diff).size, added: lines.filter((l) => /^\+(?!\+\+ )/.test(l)).length, removed: lines.filter((l) => /^-(?!-- )/.test(l)).length };
}
