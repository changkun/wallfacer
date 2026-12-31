import { afterAll, beforeAll, describe, expect, test } from 'bun:test';
import { mkdtemp, readdir, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { build } from '../build.ts';
import { deadLinks } from '../src/links.ts';
import { render } from '../src/markdown.ts';
import { doerOf } from '../src/steps.ts';
import { en, REPOSITORY, zh } from '../src/text.ts';

const repo = resolve(import.meta.dir, '../..');
let out: string;
let pages: Map<string, string>;
let css: string; // as it is published, with the colors of the console before that of the site
const own = await Bun.file(resolve(import.meta.dir, '../src/style.css')).text();

beforeAll(async () => {
  out = await mkdtemp(join(tmpdir(), 'wallfacer-site-'));
  pages = await build(out);
  css = await Bun.file(join(out, 'a', (await readdir(join(out, 'a'))).find((f) => f.startsWith('style.'))!)).text();
}, 60_000); // the limit of a test is too short for it on a computer with much to do
afterAll(() => rm(out, { recursive: true, force: true }));

describe('the built site', () => {
  // A new document that the reading order does not name would be missing here.
  test('has a page for every document of the repository', async () => {
    for (const [folder, path, index] of [['docs/guide', 'docs/', 'usage'], ['docs/guide/zh', 'zh/docs/', 'usage'], ['docs/internals', 'docs/internals/', 'internals']]) {
      const names = (await readdir(join(repo, folder))).filter((f) => f.endsWith('.md')).map((f) => f.slice(0, -3));
      expect(names.filter((name) => !pages.has(name === index ? path : `${path}${name}/`))).toEqual([]);
    }
  });

  test('can be served under any address', () => {
    for (const [path, html] of pages) expect([path, html.match(/\s(?:href|src|poster|data-src-[a-z-]+)="\/[^"]*"/g)]).toEqual([path, null]);
  });

  // The cache in front of the server keeps these files for hours.
  test('names every file beside the pages after its content', async () => {
    const files = await readdir(join(out, 'a'));
    expect(files.length).toBeGreaterThan(20);
    expect(files.filter((f) => !/\.[a-z0-9]{8,}\.[a-z0-9]+$/.test(f))).toEqual([]);
  });

  test('shows the mark in the theme of the page, and on a tab in that of the browser', () => {
    const start = pages.get('')!;
    const colors = [...start.match(/class="brand-mark"[^>]*>(<svg[^]*?<\/svg>)/)![1].matchAll(/fill="var\((--[\w-]+)\)"/g)].map((m) => m[1]);
    expect(colors).toHaveLength(2);
    for (const color of colors) expect(new Set(css.match(new RegExp(`${color}: #\\w+;`, 'g')))).toHaveProperty('size', 2);
    for (const theme of ['light', 'dark']) expect(start).toMatch(new RegExp(`rel="icon"[^>]*tab-${theme}\\.[^>]*media="\\(prefers-color-scheme: ${theme}\\)"`));
  });
  // A visitor gets it before they have asked for anything. The console itself comes after that.
  test('has a start page of at most 400 KB, with the picture of the console', async () => {
    for (const { path } of [en, zh]) {
      const html = pages.get(path)!;
      const names = [...new Set([...html.matchAll(/\/?(a\/[\w.-]+)"/g)].map((m) => m[1]))].filter((name) => !/tab-dark|app-icon|card|-dark\.|narrow/.test(name));
      expect(names.filter((name) => name.includes('demo-wide-light'))).toHaveLength(1);
      const sizes = await Promise.all(names.map(async (name) => { const body = await Bun.file(join(out, name)).bytes(); return /\.(js|css)$/.test(name) ? Bun.gzipSync(body).length : body.length; }));
      expect([path, sizes.reduce((sum, size) => sum + size, Bun.gzipSync(html).length) < 400_000]).toEqual([path, true]);
    }
  });

  // The console owns the colors. A name that it gives up would leave a part of the site without one.
  test('takes its colors from the console, in both themes', async () => {
    const tokens = await Bun.file(join(repo, 'frontend/src/styles/tokens.css')).text();
    for (const ground of tokens.matchAll(/^  --bg: [^;]+;/gm)) expect(css).toContain(ground[0]);
    const named = new Set([...css.matchAll(/(--[\w-]+):/g), ...[...pages.values()].join().matchAll(/(--[\w-]+):/g)].map((m) => m[1]));
    expect([...css.matchAll(/var\((--[\w-]+)/g)].map((m) => m[1]).filter((name) => !named.has(name))).toEqual([]);
  });
  // Mermaid measures the words of a diagram in the page and they are drawn in a button. With other
  // spaces between the letters there, the last words did not fit and were cut off.
  test('sets the letters of a button like those around it', () => {
    expect(css.match(/^button \{[^}]*\}/m)?.[0]).toContain('letter-spacing: inherit');
  });
  test('has flat areas: no gradient, and one shadow, under the window with the console', () => {
    expect(own.match(/[\w-]*gradient\(|text-shadow|drop-shadow/g)).toBeNull();
    expect(own.match(/box-shadow: (?!none)[^;]+/g)).toEqual(['box-shadow: var(--sh-pop)']);
    expect(own).toMatch(/\.demo-window \{[^}]*box-shadow: var\(--sh-pop\)/);
  });

  test('keeps the English pages in English, but for the way to the other edition', () => {
    for (const [path, html] of pages) {
      if (path.startsWith(zh.path)) continue;
      const text = html.replace(/<a [^>]*lang="zh[^>]*>[^<]*<\/a>/, '').replace(/<code[^>]*>[^<]*<\/code>/g, '');
      expect([path, text.match(/\p{Script=Han}+/gu)]).toEqual([path, null]);
    }
  });

  test('lists the released versions and leaves out what is not released', () => {
    for (const { path } of [en, zh]) {
      const html = pages.get(`${path}changelog/`)!;
      expect(html).toContain('id="v0.7.0"');
      expect(html).not.toMatch(/Unreleased|未发布/);
    }
  });

  test('leads from each page of the guide to the same one in the other language', () => {
    for (const path of ['', 'docs/', 'docs/board/', 'changelog/']) {
      const [english, chinese] = [pages.get(path)!, pages.get(`zh/${path}`)!];
      const up = (depth: number) => '../'.repeat(depth) || './';
      const depth = path.split('/').length - 1;
      expect(english).toContain(`<a href="${up(depth)}zh/${path}" lang="zh-Hans"`);
      expect(chinese).toContain(`<a href="${up(depth + 1)}${path}" lang="en"`);
      for (const html of [english, chinese]) expect(html.match(/hreflang/g)).toHaveLength(2);
      const ids = (html: string) => [...html.matchAll(/<h[1-6] id="([^"]+)"/g)].map((m) => m[1]);
      expect(ids(chinese.replace(/ id="v[\d.]+"/g, ''))).toEqual(ids(english.replace(/ id="v[\d.]+"/g, '')));
    }
  });
});

test('takes nothing from the console that needs its packages', async () => {
  const read = new Set<string>();
  const packages: string[] = [];
  const follow = async (file: string) => {
    if (read.has(file)) return;
    read.add(file);
    for (const { path } of new Bun.Transpiler({ loader: 'ts' }).scanImports(await Bun.file(file).text())) {
      const to = path.startsWith('.') ? Bun.resolveSync(path, dirname(file)) : path;
      if (to.endsWith('.ts')) await follow(to);
      else if (!path.startsWith('.') && file.includes('/frontend/')) packages.push(`${path} in ${file}`);
    }
  };
  await follow(join(repo, 'site/build.ts'));
  await follow(join(repo, 'site/test/languages.test.ts'));
  expect([...read].some((file) => file.endsWith('ui/logos.ts'))).toBe(true);
  expect(packages).toEqual([]);
});

describe('both languages', () => {
  test('describe the same switches, steps and films', () => {
    const outline = (t: typeof en) => ({
      switches: t.autonomy.switches.map((s) => s.id), steps: t.autonomy.steps.map((s) => s.id), doers: Object.keys(t.autonomy.by),
      cases: t.demo.cases.map((c) => [c.icon, ...c.films.map((f) => ('parts' in f ? [f.film, f.parts.length] : [f.film, f.page]))]), way: t.way.steps.length, facts: t.facts.rows.length, first: t.install.first.steps.map((s) => s.command),
    });
    expect(outline(zh)).toEqual(outline(en));
  });
  test('have the switches of the console, in its order', () => {
    expect(en.autonomy.switches.map((s) => s.name)).toEqual(['Tasks from issues', 'Tasks from errors', 'Start', 'Fix', 'Merge', 'Release']);
  });
  test('have a switch behind every step that Wallfacer can take over', () => {
    const idle = en.autonomy.switches.filter((s) => !en.autonomy.steps.some((step) => doerOf(step.id, [s.id]) === 'wallfacer'));
    expect(idle).toEqual([]);
  });
  // Without its script the page still has to be right about the switches that are on when it opens.
  test('list each step once, under who does it with the switches of the page', () => {
    for (const text of [en, zh]) {
      const html = pages.get(text.path)!;
      const on = [...html.matchAll(/name="(\w+)" checked/g)].map((m) => m[1]);
      expect(on.length).toBeGreaterThan(0);
      const listed = [...html.matchAll(/<div data-doer="(\w+)"[^>]*>(.*?)<\/div>/g)].flatMap(([, doer, group]) => [...group.matchAll(/data-step="(\w+)"/g)].map((m) => `${m[1]}: ${doer}`));
      expect(listed.sort()).toEqual(text.autonomy.steps.map((step) => `${step.id}: ${doerOf(step.id, on)}`).sort());
    }
  });
  test('say that nobody checks a task when Merge is on', () => {
    expect([['submit'], []].map((on) => doerOf('check', on))).toEqual(['nobody', 'you']);
  });
});

test('a file that is named by its address on GitHub is the page of the website, if it has one', () => {
  const at = `${REPOSITORY}/blob/main/`;
  const link = (file: string) => render(`[x](${at}${file})`, { file: 'CHANGELOG.zh.md', text: zh, pictureOf: () => '', pageOf: (to) => (to === 'docs/guide/zh/board.md' ? '../docs/board/' : undefined) }).html;
  expect(link('docs/guide/zh/board.md#merging')).toContain('href="../docs/board/#merging"');
  expect(link('docs/internals/api-contract.json')).toContain(`href="${at}docs/internals/api-contract.json"`);
});

test('a link or a section that leads nowhere is found', () => {
  const all = new Map([['', '<a href="docs/#one">'], ['docs/', '<h2 id="one"><a href="../#two"><a href="../gone/"><img src="../a/x.png"><img src="../a/y.png"><a href="https://example.com">']]);
  expect(deadLinks(all, new Set(['a/x.png']))).toEqual(['docs/: ../#two', 'docs/: ../gone/', 'docs/: ../a/y.png']);
});

describe('a document', () => {
  const page = (source: string) => render(source, {
    file: 'docs/guide/board.md', text: en, pageOf: (file) => (file === 'docs/guide/plan.md' ? '../plan/' : undefined), pictureOf: (name) => `a/${name}`,
  });
  test('gives sections the names that the console gives them', () => {
    expect(page('# Board\n\n## What `Done` does, and why\n\n## See also\n\n## See also').sections.map((s) => s.id)).toEqual(['what-done-does-and-why', 'see-also', 'see-also-1']);
  });
  test('has the sections of the English page in another language', () => {
    const { sections } = render('# 看板\n\n## 筛选\n\n## 列', { file: 'docs/guide/zh/board.md', text: zh, names: ['board', 'the-filter', 'columns'], pageOf: () => undefined, pictureOf: (name) => name });
    expect(sections.map((s) => `${s.id} ${s.title}`)).toEqual(['the-filter 筛选', 'columns 列']);
  });
  test('leads to the pages of the site, and to GitHub for any other file', () => {
    const { html } = page('[a](plan.md#states) [b](../../internal/runner/commit.go) [c](https://example.com) [d](#here)');
    expect([...html.matchAll(/href="([^"]+)"/g)].map((m) => m[1])).toEqual(['../plan/#states', 'https://github.com/changkun/wallfacer/blob/main/internal/runner/commit.go', 'https://example.com', '#here']);
  });
  test('shows a picture in both themes', () => {
    const { html } = page('![The board](images/board.png)');
    expect(html).toContain('src="a/images/board.png"');
    expect(html).toContain('src="a/images/board-dark.png"');
  });
  test('shows HTML as text and does not mistake a file name for an address', () => {
    const { html } = page('Run <b onclick="x()">install.sh</b>\n\n<!-- a note for editors -->');
    expect(html).toBe('<p>Run &lt;b onclick=&quot;x()&quot;&gt;install.sh&lt;/b&gt;</p>\n');
  });
});
