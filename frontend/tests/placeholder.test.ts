import { readFileSync } from 'node:fs';
import { expect, it } from 'vitest';

// Git tracks a file in dist/, without which the Go program does not compile
// before the console is built. A build empties dist/ and fills it from public/.
it('a build leaves the file that git tracks in dist as it was', () => {
  const read = (folder: string) => readFileSync(`${folder}/PLACEHOLDER.txt`, 'utf8');
  expect(read('public')).toBe(read('dist'));
});
