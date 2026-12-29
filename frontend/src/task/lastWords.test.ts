import { expect, it } from 'vitest';
import { lastWords } from './lastWords';

const said = (...blocks: string[]) => { const last = lastWords(blocks.join('\n\n')); return last && `${last.asks ? '? ' : ''}${last.text}`; };

it('is the question of an answer, wherever its choices stand', () => {
  expect(said('`tally logout` removes the token. A second time it does nothing.', 'The server still accepts it. Shall I also tell it that the token is no longer used?')).toBe('? Shall I also tell it that the token is no longer used?');
  expect(said('I can go on in two ways.', 'Which one do you want?', '- Keep the file\n- Use SQLite')).toBe('? Which one do you want?');
  expect(said('Shall I replace the waiting? Without it the tests take 40 ms.')).toBe('? Shall I replace the waiting?');
  expect(said('用一个文件还是数据库？')).toBe('? 用一个文件还是数据库？');
});

it('is what was done where nothing is asked now', () => {
  expect(said('Added `docs/backup.md` with four steps. I followed them **once** with a file of my own.')).toBe('Added docs/backup.md with four steps.');
  expect(said('Done! I made a `requirements.txt` with `unidecode`. People can now clone the repository — all 24 tests pass.')).toBe('I made a requirements.txt with unidecode.');
  expect(said('Done! I made `setup.py`. It has:', '- **name**: "slug"', '**Checked:**\n✓ `pip install -e .` works\n✓ All tests pass')).toBe('I made setup.py.');
  expect(said('✅ Done! I removed three comments that repeated what the code does:\n- `# lower case`\n- `# no spaces`', 'The others stay.')).toBe('I removed three comments that repeated what the code does.');
  expect(said('## Done', '- Read tabs\n- The tests pass')).toBe('The tests pass');
  expect(said('Done! I changed `slug.py`, so that commas go. The function now:', '1. Removes commas\n2. Joins spaces', 'All cases pass:\n- Commas\n- Spaces')).toBe('I changed slug.py, so that commas go.');
  expect(said("**Task complete!** I've updated `slug()`, so that dashes go.", 'It now:', '- Strips\n- Collapses')).toBe("I've updated slug(), so that dashes go.");
  expect(said('The line goes away after `tally stop`.', '**PASS**')).toBe('The line goes away after tally stop.');
  expect(said('It is there.', '```sh\nwhat? is this?\n```')).toBe('It is there.');
});

it('is no question where one stands in code or in a quotation', () => {
  expect(said('All cases pass:\n- ✓ `slug("What is REST?")` → `"what-is-rest"`\n- ✓ Commas are gone too')).toBe('✓ Commas are gone too');
  expect(said('Titles like "What is REST?" now become `what-is-rest`.')).toBe('Titles like "What is REST?" now become what-is-rest.');
  expect(said('Die Seite „Hilfe“ sagt jetzt “Was ist das?” in einer Zeile.')).toBe('Die Seite „Hilfe“ sagt jetzt “Was ist das?” in einer Zeile.');
  expect(said('Shall the page "What is REST?" stay (or shall I delete it?)')).toBe('? Shall the page "What is REST?" stay (or shall I delete it?)');
});

it('is nothing where nothing was said', () => {
  expect([said(), said('**PASS**'), lastWords(undefined)]).toEqual([null, null, null]);
});
