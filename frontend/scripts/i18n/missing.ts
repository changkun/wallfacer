// Says what a language still needs, as lines that can be put into its tables:
//
//   bun run texts zh            how many texts of each folder have no entry
//   bun run texts zh board      those of one folder, and its texts that are not looked up yet
//   bun run texts zh --page     all texts beside each other, as a page to read them through
import { writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { LANGUAGES } from '../../src/i18n/index.ts';
import { comparison } from './compare.ts';
import { allTexts, folderOf } from './messages.ts';
import { neededOf, plainOf, tablesOf } from './tables.ts';

const [language = 'zh', folder] = process.argv.slice(2);
const texts = allTexts();
const inScripts = plainOf(texts);
const needed = neededOf(language, texts.asked);
const tables = await tablesOf(language);
const has = new Set(tables.flatMap(({ table }) => Object.keys(table)));
const missing = [...needed].filter(([key]) => !has.has(key));

if (folder === '--page') {
  const file = join(tmpdir(), `wallfacer-texts-${language}.html`);
  const { name = language } = (LANGUAGES as Record<string, { name?: string }>)[language] ?? {};
  writeFileSync(file, comparison(language, name, tables, needed));
  console.log(file);
} else if (folder) {
  const own = missing.filter(([, { folders }]) => folders.has(folder));
  for (const [title, isHere] of [[`${folder}.ts`, (n: number) => n === 1], ['shared.ts', (n: number) => n > 1]] as const) {
    const lines = own.filter(([, { folders }]) => isHere(folders.size));
    if (lines.length) console.log(`\n// ${title}`);
    for (const [key, { files }] of lines) console.log(`  ${JSON.stringify(key)}: '', // ${[...files].join(', ')}`);
  }
  const plain = inScripts.filter(({ file }) => folderOf(file) === folder);
  if (plain.length) console.log('\n// In a script, and not in t():');
  for (const { file, line, text } of plain) console.log(`// ${file}:${line} ${JSON.stringify(text)}`);
} else {
  const folders = [...new Set([...texts.asked, ...inScripts].map(({ file }) => folderOf(file)))].sort();
  for (const name of folders) {
    const [entries, scripts] = [missing.filter(([, at]) => at.folders.has(name)).length, inScripts.filter(({ file }) => folderOf(file) === name).length];
    if (entries || scripts) console.log(`${name.padEnd(14)}${String(entries).padStart(5)} without an entry${String(scripts).padStart(6)} not in t()`);
  }
}
