// The source of what agents of the demo data have made to be looked at. The recording has the list
// and vite.demo.config.ts the pages themselves, both from the same folder.
import { answerTo } from './answers';
import type { Given } from './transport';

const MADE = '../scripts/ui-shots/seed/pages/';
const sources = import.meta.glob<string>('../scripts/ui-shots/seed/pages/**/*.{html,svg}', { import: 'default', query: '?raw' });

/** What the server says about the file at this path when it is an artifact. */
export async function sourceOfArtifact(path: string | null): Promise<Given | undefined> {
  const { pages } = await answerTo('GET /pages', '/pages');
  const made = pages.find((page) => `${page.folder}/${page.path}` === path);
  const body = made && await sources[MADE + made.path]?.();
  return body === undefined ? undefined : { status: 200, headers: { 'Content-Type': 'text/plain; charset=utf-8', ETag: '"1"' }, body };
}
