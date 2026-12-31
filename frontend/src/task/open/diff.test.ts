import { describe, expect, it } from 'vitest';
import { parseDiff, placeOf, placeOfCode } from './diff';

const file = (path: string, body: string) => `diff --git a/${path} b/${path}\nindex 1..2 100644\n--- a/${path}\n+++ b/${path}\n${body}`;
const lines = (patch: string) => parseDiff(patch)[0].lines.map((l) => `${l.kind} ${l.oldLine ?? '-'} ${l.newLine ?? '-'} ${l.text}`);

describe('the line of a comment that was written on GitHub', () => {
  const files = parseDiff(file('a.go', '@@ -3,4 +3,5 @@\n one()\n-two()\n+three()\n+three()\n four()\n }\n'));
  const at = (code: string, line: number, over = {}) => {
    const place = placeOfCode(files, { repository: 'tally', path: 'a.go', removed: false, line, code, ...over });
    const found = files[0].lines.find((l) => placeOf(files[0], l) === place);
    return found && `${found.kind} ${found.newLine ?? found.oldLine}`;
  };

  it('is the one with its number, or the only one that says the same after later work', () => {
    expect([at('three()', 5), at('four()', 90), at('two()', 4, { removed: true })]).toEqual(['add 5', 'ctx 6', 'del 4']);
  });

  it('is nowhere when it says something else now, when several say the same, or for a whole file', () => {
    expect([at('five()', 5), at('three()', 90), at('', 0), at('one()', 3, { path: 'b.go' }), at('five()', 3)]).toEqual(Array(5).fill(undefined));
  });

  it('is looked for in its own repository when there are several', () => {
    const both = parseDiff(`=== app ===\n${file('a.go', '@@ -1 +1 @@\n-x\n+y\n')}=== api ===\n${file('a.go', '@@ -1 +1 @@\n-x\n+y\n')}`);
    const inOne = (repository: string) => placeOfCode(both, { repository, path: 'a.go', removed: false, line: 1, code: 'y' });
    expect([inOne('app'), inOne('api'), inOne('web')]).toEqual([placeOf(both[0], both[0].lines.at(-1)!), placeOf(both[1], both[1].lines.at(-1)!), '']);
  });
});

describe('the changes of a task', () => {
  it('are none for an empty patch', () => {
    expect(parseDiff('')).toEqual([]);
    expect(parseDiff('\n')).toEqual([]);
  });

  it('count and number the lines of both sides', () => {
    const [a] = parseDiff(file('a.ts', '@@ -3,3 +3,4 @@ function x\n same\n-old\n+new\n+more\n end\n'));
    expect([a.path, a.adds, a.dels, a.change]).toEqual(['a.ts', 2, 1, 'changed']);
    expect(lines(file('a.ts', '@@ -3,3 +3,4 @@ function x\n same\n-old\n+new\n+more\n end\n'))).toEqual([
      'cut - - x', 'ctx 3 3 same', 'del 4 - old', 'add - 4 new', 'add - 5 more', 'ctx 5 6 end',
    ]);
  });

  it('take a line of code for a line of code, whatever it looks like', () => {
    expect(lines(file('q.sql', '@@ -1,2 +1,4 @@\n--- a comment\n+++ counter\n+=== x ===\n+@@ -1 +1 @@\n x\n'))).toEqual([
      'cut - - ', 'del 1 - -- a comment', 'add - 1 ++ counter', 'add - 2 === x ===', 'add - 3 @@ -1 +1 @@', 'ctx 2 4 x',
    ]);
  });

  it.each([
    ['a.go', 'func (s *Server) report(w http.ResponseWriter, r *http.Request) {', 'report'],
    ['a.go', 'type Page struct {', 'Page'],
    ['a.go', 'import (', ''],
    ['a.ts', 'export async function load<T>(id: string) {', 'load'],
    ['a.ts', 'export const useNow = (every = 1000) => {', 'useNow'],
    ['a.vue', "const files = ref<string[]>([]);", ''],
    ['a.test.ts', "describe('a class of its own', () => {", ''],
    ['a.py', 'class Report(Base):', 'Report'],
    ['a.py', '    async def total(self):', 'total'],
    ['a.rb', 'def self.total', 'self.total'],
    ['a.rs', 'impl<T> Page<T> {', 'Page'],
    ['a.rs', 'pub(crate) fn total(&self) -> u32 {', 'total'],
    ['a.c', 'static int page_total(struct page *p)', 'page_total'],
    ['a.cpp', 'void Page::total() const', 'Page::total'],
    ['a.sh', 'main() {', 'main'],
    ['a.css', 'body {', ''],
    ['a.md', 'Type names are set in the head.', ''],
  ])('name the function after a cut: %s, %s', (path, head, name) => {
    expect(parseDiff(file(path, `@@ -40,1 +40,1 @@ ${head}\n-a\n+b\n`))[0]!.lines[0]).toMatchObject({ kind: 'cut', text: name });
  });

  it('belong to the repository named before them', () => {
    const patch = `=== api ===\n${file('a.go', '@@ -1 +1 @@\n-a\n+b\n')}\n=== web ===\n${file('a.go', '@@ -1 +1 @@\n-a\n+b\n')}`;
    expect(parseDiff(patch).map((f) => [f.repository, f.path, f.lines.length])).toEqual([['api', 'a.go', 3], ['web', 'a.go', 3]]);
  });

  it('say when a file is new, gone, moved or binary', () => {
    const patch = [
      'diff --git a/new.txt b/new.txt', 'new file mode 100644', '--- /dev/null', '+++ b/new.txt', '@@ -0,0 +1 @@', '+x', '\\ No newline at end of file',
      'diff --git a/gone.txt b/gone.txt', 'deleted file mode 100644', '--- a/gone.txt', '+++ /dev/null', '@@ -1 +0,0 @@', '-x',
      'diff --git a/old name.md b/docs/new name.md', 'similarity index 100%', 'rename from old name.md', 'rename to docs/new name.md',
      'diff --git a/logo.png b/logo.png', 'index 1..2 100644', 'Binary files a/logo.png and b/logo.png differ', '',
    ].join('\n');
    expect(parseDiff(patch).map((f) => [f.path, f.from, f.change, f.binary])).toEqual([
      ['new.txt', '', 'added', false], ['gone.txt', '', 'deleted', false], ['docs/new name.md', 'old name.md', 'moved', false], ['logo.png', '', 'changed', true],
    ]);
    expect(parseDiff(patch)[0].lines.at(-1)).toMatchObject({ kind: 'note' });
  });

  it('read a path that git has put in quotes', () => {
    const patch = 'diff --git "a/\\303\\274bung \\"1\\".md" "b/\\303\\274bung \\"1\\".md"\nnew file mode 100644\nindex 0..1\n';
    expect(parseDiff(patch).map((f) => f.path)).toEqual(['übung "1".md']);
  });
});
