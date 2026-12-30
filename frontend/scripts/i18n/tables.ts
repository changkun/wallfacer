// The tables of a language, and what the console still lacks in it.
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Table } from '../../src/i18n';
import { folderOf, type Asked, type Doubt, type Texts } from './messages.ts';

const TABLES = join(import.meta.dirname, '../../src/i18n/');

export interface OneTable {
  /** That of its file: a folder of the console, "shared" for what several have, or "answers" for the server. */
  name: string;
  table: Table;
}

export async function tablesOf(language: string): Promise<OneTable[]> {
  const names = readdirSync(`${TABLES}${language}`).filter((f) => f.endsWith('.ts') && f !== 'index.ts').map((f) => f.slice(0, -3)).sort();
  return Promise.all(names.map(async (name) => ({ name, table: Object.values(await import(`${TABLES}${language}/${name}.ts`) as Record<string, Table>)[0]! })));
}

const lines = (file: string) => readFileSync(join(import.meta.dirname, file), 'utf8').split('\n').filter(Boolean);
/** Names and examples, which are the same in every language. */
export const NAMES = lines('names.txt').map((name) => name.replaceAll('\\n', '\n'));
/** What a script has for a program, or as a name in this one place: "file: text". */
export const PLAIN = lines('plain.txt').map((line) => line.replaceAll('\\n', '\n'));

/** Where the console asks for a text. */
export interface Asks {
  folders: Set<string>;
  files: Set<string>;
}

/** Every key that needs an entry, with the folders and files that ask for it. A language without a form for one needs none for it. */
export function neededOf(language: string, asked: Asked[]): Map<string, Asks> {
  const hasOne = new Intl.PluralRules(language).select(1) === 'one';
  const needed = new Map<string, Asks>();
  for (const { key, file, one } of asked) {
    if ((one && !hasOne) || NAMES.includes(key)) continue;
    const at = needed.get(key) ?? { folders: new Set(), files: new Set() };
    at.folders.add(folderOf(file));
    at.files.add(file);
    needed.set(key, at);
  }
  return needed;
}

export const plainOf = (texts: Texts): Doubt[] => texts.plain.filter(({ file, text }) => !NAMES.includes(text) && !PLAIN.includes(`${file}: ${text}`));
