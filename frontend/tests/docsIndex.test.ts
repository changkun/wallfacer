// The list of the guide's pages in the command palette (docIndex.ts) is
// generated from the Reading Order in docs/guide/usage.md and in the Chinese one
// beside it, which the Go server also parses for the list beside the docs. This
// test fails when they drift: re-run `node frontend/scripts/gen-docs-index.mjs`
// after editing one of them.
import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { resolve } from 'node:path';
// eslint-disable-next-line import/no-relative-packages
import { parseReadingOrder, renderDocsTs } from '../scripts/gen-docs-index.mjs';

const root = resolve(process.cwd(), '..');
const list = (file: string) => parseReadingOrder(readFileSync(resolve(root, file), 'utf8'));
const lists = { en: list('docs/guide/usage.md'), zh: list('docs/guide/zh/usage.md') };

describe('docs index generation', () => {
  it('checked-in docIndex.ts matches what the generator produces from usage.md', () => {
    const generated = renderDocsTs(lists);
    const checkedIn = readFileSync(resolve(process.cwd(), 'src/docs/docIndex.ts'), 'utf8');
    expect(checkedIn).toBe(generated);
  });

  it('every reading-order slug resolves to a guide file, and vice versa', () => {
    const slugs = lists.en.map((e) => e.slug);
    expect(slugs.length).toBeGreaterThanOrEqual(10);
    const files = readdirSync(resolve(root, 'docs/guide'))
      .filter((f) => f.endsWith('.md'))
      .map((f) => `guide/${f.replace(/\.md$/, '')}`);
    for (const slug of slugs) {
      expect(files, `reading order links ${slug}.md`).toContain(slug);
    }
    for (const file of files) {
      if (file === 'guide/usage') continue; // the index document itself
      expect(slugs, `docs/${file}.md is orphaned from the reading order`).toContain(file);
    }
  });

  it('the Chinese list has the same pages in the same sections', () => {
    const outline = (entries: { slug: string; section: string }[]) => {
      const sections = [...new Set(entries.map((e) => e.section))];
      return entries.map((e) => `${sections.indexOf(e.section)} ${e.slug}`);
    };
    expect(outline(lists.zh)).toEqual(outline(lists.en));
    expect(lists.zh.filter((e) => !/\p{Script=Han}/u.test(e.title + e.section) || !e.desc)).toEqual([]);
  });
});
