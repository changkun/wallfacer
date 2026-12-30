import { fileURLToPath } from 'node:url';
import type { Plugin } from 'vite';
import { rewrite } from './page.ts';

const FOLDER = fileURLToPath(new URL('../../src/i18n', import.meta.url));
const isPage = (id: string) => id.endsWith('.vue') && !id.includes('/node_modules/');

/** Has the texts of every template looked up in the language of the console, see page.ts. It stands before the plugin of Vue. */
export const textsInLanguage: Plugin = {
  name: 'texts-in-language',
  enforce: 'pre',
  transform(source, id) {
    if (!isPage(id)) return null;
    const { code, map } = rewrite(source, id, FOLDER);
    return { code, map };
  },
  // The plugin of Vue compares a changed file with what it got from here, so it has to read the same.
  handleHotUpdate(change) {
    if (!isPage(change.file)) return;
    const { read } = change;
    change.read = async () => rewrite(await read(), change.file, FOLDER).code;
  },
};
