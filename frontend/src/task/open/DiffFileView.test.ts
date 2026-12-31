import { expect, it } from 'vitest';
import { press, show, stores } from '../../../tests/page';
import DiffFileView from './DiffFileView.vue';
import { parseDiff } from './diff';

const patch = (head: string, lines: string) => `=== app ===\ndiff --git a/x.ts b/x.ts\n${head}\n${lines}`;
it('begins closed where its page is a list of files first, and a press opens it', async () => {
  const [file] = parseDiff(patch('--- a/x.ts\n+++ b/x.ts', '@@ -1,1 +1,1 @@\n-const b = 2;\n+const b = 3;'));
  const { host } = await show(DiffFileView, { pinia: stores(), props: { file, several: true, folded: true } });
  expect(host.textContent).not.toContain('const b = 3;');
  await press('x.ts');
  expect(host.textContent).toContain('const b = 3;');
});

it('has one column of numbers where all of the file is new or gone, and no cut before its first line', async () => {
  const numbersOf = async (text: string) => {
    const [file] = parseDiff(text);
    const { host } = await show(DiffFileView, { pinia: stores(), props: { file } });
    expect(host.querySelector('[role="separator"]')).toBeNull();
    return [...host.querySelectorAll('.diff-line')].map((line) => [...line.querySelectorAll('.diff-line__no')].map((no) => no.textContent));
  };
  expect(await numbersOf(patch('new file mode 100644\n--- /dev/null\n+++ b/x.ts', '@@ -0,0 +1,2 @@\n+const a = 1;\n+const b = 2;'))).toEqual([['1'], ['2']]);
  expect(await numbersOf(patch('deleted file mode 100644\n--- a/x.ts\n+++ /dev/null', '@@ -1,1 +0,0 @@\n-const a = 1;'))).toEqual([['1']]);
  expect(await numbersOf(patch('--- a/x.ts\n+++ b/x.ts', '@@ -1,2 +1,2 @@\n const a = 1;\n-const b = 2;\n+const b = 3;'))).toEqual([['1', '1'], ['2', ''], ['', '2']]);
});
