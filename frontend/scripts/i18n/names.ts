// Prints every text that has a translation, as [English, translation] in JSON. The checks of the
// screens run in Node, which cannot read the tables in every version; see ui-shots/language.mjs.
import { readdirSync } from 'node:fs';
import { join } from 'node:path';
import { tablesOf } from './tables.ts';

const languages = readdirSync(join(import.meta.dirname, '../../src/i18n'), { withFileTypes: true }).filter((entry) => entry.isDirectory());
const tables = await Promise.all(languages.map(({ name }) => tablesOf(name)));
console.log(JSON.stringify(tables.flat().flatMap(({ table }) => Object.entries(table))));
