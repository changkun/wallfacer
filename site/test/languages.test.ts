// The Chinese guide and changelog say what the English ones say: the same pages and versions, with
// the same sections, links, pictures, tables, commands and names of buttons as the console has.
import { describe, expect, test } from 'bun:test';
import { readdir } from 'node:fs/promises';
import { posix, resolve } from 'node:path';
import MarkdownIt from 'markdown-it';
import { zh as said } from '../../frontend/src/i18n/zh/index.ts';
import { sectionsOf } from '../src/changelog.ts';
import { en, zh } from '../src/text.ts';

const repo = resolve(import.meta.dir, '../..');
const md = new MarkdownIt({ linkify: false });
const read = async (file: string) => (await Bun.file(resolve(repo, file)).text()).replace(/<!--[\s\S]*?-->/g, '');
const pagesIn = async (folder: string) => (await readdir(resolve(repo, folder))).filter((name) => name.endsWith('.md')).sort();

type Token = ReturnType<typeof md.parse>[number];
interface Outline { headings: string; links: string[]; pictures: string[]; code: string[]; blocks: string; tables: string[]; lists: string; bold: string[]; text: string }

/** What a text has besides its sentences. */
function outline(source: string, file: string): Outline {
  const tokens = md.parse(source, {});
  const inline = tokens.flatMap((token) => token.children ?? []);
  const count = (type: string) => tokens.filter((token) => token.type === type).length;
  const tables: string[] = [];
  for (const [i, token] of tokens.entries()) {
    if (token.type !== 'table_open') continue;
    const inside = tokens.slice(i, tokens.findIndex((t, at) => at > i && t.type === 'table_close'));
    tables.push(`${inside.filter((t) => t.type === 'tr_open').length} rows, ${inside.filter((t) => t.type === 'th_open').length} columns`);
  }
  const bold: string[] = [];
  let open = -1;
  inline.forEach((token: Token, i) => {
    if (token.type === 'strong_open') open = i + 1;
    if (token.type === 'strong_close') bold.push(inline.slice(open, i).map((t) => t.content).join(''));
  });
  // The page of another language has the same address, but for the folder of the language.
  const target = (href: string) => {
    if (/^[a-z]+:|^#/i.test(href)) return href.replace('/docs/guide/zh/', '/docs/guide/');
    const [path, section] = href.split('#');
    return posix.join(posix.dirname(file), path).replace('docs/guide/zh/', 'docs/guide/').replace('CHANGELOG.zh.md', 'CHANGELOG.md') + (section ? `#${section}` : '');
  };
  return {
    headings: tokens.filter((t) => t.type === 'heading_open').map((t) => t.tag).join(' '),
    links: inline.filter((t) => t.type === 'link_open').map((t) => target(t.attrGet('href')!)).sort(),
    pictures: inline.filter((t) => t.type === 'image').map((t) => t.attrGet('src')!),
    code: [...new Set(inline.filter((t) => t.type === 'code_inline').map((t) => t.content))].sort(),
    blocks: tokens.filter((t) => t.type === 'fence' || t.type === 'code_block').map((t) => t.info || 'plain').join(' '),
    tables, bold,
    lists: `${count('bullet_list_open')} and ${count('ordered_list_open')} lists, ${count('list_item_open')} entries`,
    text: tokens.filter((t) => t.type === 'inline').map(({ children }) => children!.map((t) => (t.type === 'code_inline' ? '`' : t.type === 'text' ? t.content : t.type === 'softbreak' ? '\n' : '')).join('')).join('\n'),
  };
}

/** The versions of a changelog by their name, and the whole of any other file. The release leaves nothing under "Unreleased". */
const partsOf = (source: string, english: string, file: string) => (file.startsWith('CHANGELOG')
  ? new Map(sectionsOf(source, english).filter(({ body }) => body.trim()).map(({ heading, body }) => [heading.split(' ')[0], body]))
  : new Map([['', source]]));

/** Asterisks that are still there stand beside a sign, where Markdown sees no bold: **发布…**的. */
const NOT_SAID = /\*\*|容器|沙箱|您|！|—|[\p{Script=Han}][A-Za-z0-9]|[A-Za-z0-9][\p{Script=Han}]|[\p{Script=Han}][,;:?!]/gu;
/** Names of a button that another service has, too. */
const OF_OTHERS: Record<string, string[]> = { 'docs/guide/configuration.md': ['Create'] };
const FILES = [...(await pagesIn('docs/guide')).map((name) => [`docs/guide/${name}`, `docs/guide/zh/${name}`]), ['CHANGELOG.md', 'CHANGELOG.zh.md']];

test('has every page of the guide in Chinese, and no other', async () => {
  expect(await pagesIn('docs/guide/zh')).toEqual(await pagesIn('docs/guide'));
});
test('has the pictures of the guide from the console in Chinese', async () => {
  const pictures = async (folder: string) => (await readdir(resolve(repo, folder))).sort();
  expect(await pictures('docs/guide/zh/images')).toEqual(await pictures('docs/guide/images'));
});

test('has the names of the console on the start page', () => {
  const inChinese = (names: string[]) => names.map((name) => said[name] ?? name);
  expect(zh.autonomy.switches.map((s) => s.name)).toEqual(inChinese(en.autonomy.switches.map((s) => s.name)));
  // The first film goes through several pages, and its name is one of the website.
  expect(zh.demo.films.slice(1).map((f) => f.name)).toEqual(inChinese(en.demo.films.slice(1).map((f) => f.name)));
});

test('takes the Chinese text of a version from 未发布 after the release', () => {
  const english = '# Changelog\n\n## Unreleased\n\n## v2.0.0 - 2027-01-02\n\nTwo.\n\n## v1.0.0 - 2027-01-01\n\nOne.\n';
  const text = '# 更新日志\n\n## 未发布\n\n二。\n\n## v1.0.0 - 2027-01-01\n\n一。\n';
  expect(sectionsOf(text, english).map((s) => `${s.heading}: ${s.body.trim()}`)).toEqual(['v2.0.0 - 2027-01-02: 二。', 'v1.0.0 - 2027-01-01: 一。']);
});

describe.each(FILES)('%s', async (file, chinese) => {
  // One that is not there yet says nothing of what the English one says, and the others are still compared.
  const [english, translated] = await Promise.all([read(file), read(chinese).catch(() => '')]);
  const [parts, own] = [partsOf(english, english, file), partsOf(translated, english, chinese)];

  test('has the same parts', () => {
    expect([...own.keys()]).toEqual([...parts.keys()]);
    if (file === 'CHANGELOG.md') expect(sectionsOf(translated, english).filter((s) => s.own.startsWith('v') && s.own !== s.heading).map((s) => `${s.own} beside ${s.heading}`)).toEqual([]);
  });

  for (const [name, source] of parts) {
    const [theirs, ours] = [outline(source, file), outline(own.get(name) ?? '', chinese)];
    test(`says the same in Chinese ${name}`, () => {
      const { bold, text, code, ...rest } = theirs;
      const { bold: ownBold, text: ownText, code: ownCode, ...ownRest } = ours;
      expect(ownRest).toEqual(rest);
      expect({ missing: code.filter((c) => !ownCode.includes(c)), more: ownCode.filter((c) => !code.includes(c)) }).toEqual({ missing: [], more: [] });
      expect([...new Set(text.match(/\d+(?:[.,]\d+)*/g))].filter((n) => !ownText.includes(n)), 'numbers that are missing').toEqual([]);
    });
    // A version that is out names what its console had.
    if (file !== 'CHANGELOG.md' || name === 'Unreleased') test(`names what is in the console as the console does ${name}`, () => {
      const names = [...new Set(theirs.bold)].filter((word) => Object.hasOwn(said, word) && !OF_OTHERS[file]?.includes(word));
      const ownText = ours.bold.join('\n');
      const known = (word: string) => Object.entries(said).filter(([key]) => key === word || key.startsWith(`${word}|`)).map(([, value]) => value);
      expect(names.filter((word) => !known(word).some((value) => ownText.includes(value))).map((word) => `${word}: ${known(word).join(' or ')}`)).toEqual([]);
    });
    test(`is set as Chinese is ${name}`, () => {
      expect([...ours.text.matchAll(NOT_SAID)].map((m) => ours.text.slice(Math.max(0, m.index - 12), m.index + 12))).toEqual([]);
    });
  }
});
