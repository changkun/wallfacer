// A page with every text of the console beside its translation, for the person who reads a
// language through. A translation can be changed there, and the changes copied as lines for the tables.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import type { Asks, OneTable } from './tables.ts';

const PAGE = readFileSync(join(import.meta.dirname, 'compare.html'), 'utf8');

const MARKS: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' };
const escape = (text: string) => text.replace(/[&<>"]/g, (mark) => MARKS[mark]!);
/** A text with the places of its values marked. */
const shown = (text: string) => escape(text).replace(/\{\d+\}/g, '<i>$&</i>');

/** What several folders have and what the server says come first and last. */
const PLACE: Record<string, [number, string]> = { shared: [0, 'In several places'], answers: [2, 'Said by the server'] };
const placeOf = (name: string) => PLACE[name] ?? [1, name[0]!.toUpperCase() + name.slice(1)];

/** The texts of each table. One without a translation stands where its entry belongs. */
function partsOf(tables: OneTable[], needed: Map<string, Asks>) {
  const parts = new Map(tables.map(({ name, table }) => [name, new Map(Object.entries(table))]));
  const has = new Set(tables.flatMap(({ table }) => Object.keys(table)));
  for (const [key, { folders }] of needed) {
    if (has.has(key)) continue;
    const name = folders.size > 1 ? 'shared' : [...folders][0]!;
    parts.set(name, (parts.get(name) ?? new Map<string, string>()).set(key, ''));
  }
  return [...parts].filter(([, texts]) => texts.size).sort(([a], [b]) => placeOf(a)[0] - placeOf(b)[0] || a.localeCompare(b));
}

function rowOf(key: string, said: string, files: string[]): string {
  const [english, meaning] = key.split(/\|(?=[^|]*$)/) as [string, string?];
  const where = files.map((file) => file.replace(/^src\//, ''));
  return `<tr data-key="${escape(key)}"><td>${shown(english)}${meaning ? ` <small>${escape(meaning)}</small>` : ''}</td>`
    + `<td><span class="said" data-was="${escape(said)}">${shown(said)}</span></td><td title="${escape(where.join(', '))}">${escape(where[0] ?? '')}</td></tr>`;
}

/** The page for a language: `code` is the name of its folder, `name` what it calls itself. */
export function comparison(code: string, name: string, tables: OneTable[], needed: Map<string, Asks>): string {
  const parts = partsOf(tables, needed);
  const filled: Record<string, string> = {
    NAME: escape(code), LANGUAGE: escape(name), COUNT: parts.reduce((n, [, texts]) => n + texts.size, 0).toLocaleString('en'),
    PARTS: parts.map(([table, texts]) => `<a href="#${table}">${placeOf(table)[1]}<span>${texts.size}</span></a>`).join(''),
    TEXTS: parts.map(([table, texts]) => `<section id="${table}"><h2>${placeOf(table)[1]}</h2><table><tbody>${[...texts].map(([key, said]) => rowOf(key, said, [...needed.get(key)?.files ?? []])).join('')}</tbody></table></section>`).join(''),
  };
  return PAGE.replace(/%([A-Z]+)%/g, (_, at: string) => filled[at]!);
}
