// A page of the docs, made from its Markdown: the text with links that lead to
// pages of the console, and the headings for the list of contents.
import { language } from '../i18n';
import { headingIds, renderDocument } from '../lib/markdown';

/** What asks the server for the docs in the language of the console. A page that is only in English comes in English. */
export const inThisLanguage = (): { lang?: string } => (language === 'en' ? {} : { lang: language });

export interface Heading {
  id: string;
  text: string;
  level: 2 | 3;
}

export interface DocPage {
  /** From the first line, which is not in the html: the page shows it as its heading. */
  title: string;
  html: string;
  contents: Heading[];
}

/** The address in the console of what a file of the docs links to. A page has the same one in each language. */
function addressOf(href: string, folder: string, language?: string): string | null {
  if (/^([a-z][a-z0-9+.-]*:|\/\/|#)/i.test(href)) return null;
  const { pathname, hash } = new URL(href, `http://docs/docs/${folder}/`);
  const page = language && pathname.startsWith(`/docs/${folder}/`) ? pathname.replace(`/${folder}/`, `/${folder.slice(0, -language.length - 1)}/`) : pathname;
  return page.startsWith('/docs/') && page.endsWith('.md') ? page.slice(0, -3) + hash : null;
}

/** The title in the first line, and what comes after it. */
function parts(markdown: string): { title: string; text: string } {
  const [, title = '', text] = /^(?:# (.*)\r?\n)?([\s\S]*)$/.exec(markdown)!;
  return { title, text };
}

/** `of` is for a page in another language: which one it is, and the page in English, which has the names of the sections. */
export function docPage(markdown: string, slug: string, of?: { language: string; english: string }): DocPage {
  const { title, text } = parts(markdown);
  const folder = [slug.slice(0, Math.max(0, slug.lastIndexOf('/'))), of?.language].filter(Boolean).join('/');
  const ids = of && headingIds(parts(of.english).text);
  const doc = new DOMParser().parseFromString(renderDocument(text, { baseDir: folder, ids }), 'text/html');
  for (const link of doc.querySelectorAll('a[href]')) {
    const address = addressOf(link.getAttribute('href')!, folder, of?.language);
    if (address) link.setAttribute('href', address);
  }
  const contents = [...doc.querySelectorAll('h2[id], h3[id]')].map((h): Heading => ({
    id: h.id, text: h.textContent ?? '', level: h.tagName === 'H2' ? 2 : 3,
  }));
  return { title, html: doc.body.innerHTML, contents };
}

/**
 * Which heading the reader is under: the last one above a line near the top of
 * the window, or the first. Toward the end of the page the line moves down, so
 * that the last headings, which cannot reach the top, get their turn.
 */
export function headingRead(tops: number[], scrolled: number, height: number, full: number): number {
  const end = Math.max(0, full - height);
  const from = Math.max(0, end - height);
  const near = end > from ? Math.max(0, (scrolled - from) / (end - from)) : 0;
  const line = scrolled + 80 + near * (height - 80);
  return Math.max(0, tops.findLastIndex((top) => top <= line));
}
