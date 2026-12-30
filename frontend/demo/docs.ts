// The guide and the technical reference, which are files of the repository.
import type { DocEntry, DocSearchHit } from '../src/api/types.gen';
import { docIndex } from '../src/docs/docIndex';
import { inThisLanguage } from '../src/docs/page';
import { answerTo } from './answers';

const files = import.meta.glob<string>(['../../docs/guide/**/*.md', '../../docs/internals/*.md'], { import: 'default', query: '?raw' });

/** The text of a page, in a language if there is one in it, or undefined for a page that there is not. */
export const docText = (slug: string, lang = ''): Promise<string> | undefined => (
  files[`../../docs/${slug.replace(/[^/]+$/, `${lang}/$&`)}.md`] ?? files[`../../docs/${slug}.md`])?.();

/** The pages as the server lists them. The recording has them in English. */
export async function listDocs(): Promise<DocEntry[]> {
  const inEnglish = await answerTo('GET /api/docs', '/api/docs');
  return inEnglish.map((entry) => {
    const { title, section } = docIndex.find(({ slug }) => slug === entry.slug) ?? entry;
    return { ...entry, title, ...(section && { section }) };
  });
}
const MOST = 20;

/** Finds words in the titles and the texts, those in a title first. */
export async function searchDocs(words: string): Promise<DocSearchHit[]> {
  const wanted = words.toLowerCase();
  if (wanted.length < 2) return [];
  const look = async ({ slug, title }: DocEntry) => {
    const text = (await docText(slug, inThisLanguage().lang) ?? '').replace(/^---\n[^]*?\n---\n/, '');
    const line = text.split('\n').find((l) => l.toLowerCase().includes(wanted) && !l.startsWith('#')) ?? '';
    const plain = line.replace(/[`*|]|\]\([^)]*\)|\[/g, '').trim();
    const from = Math.max(0, plain.toLowerCase().indexOf(wanted) - 50);
    return { slug, title, snippet: plain.slice(from, from + 140), inTitle: title.toLowerCase().includes(wanted), inText: !!line };
  };
  const hits = (await Promise.all((await listDocs()).map(look))).filter((h) => h.inTitle || h.inText);
  return hits.sort((a, b) => Number(b.inTitle) - Number(a.inTitle)).slice(0, MOST).map(({ slug, title, snippet }) => ({ slug, title, snippet }));
}
