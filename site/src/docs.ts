// The guide, the technical reference and the changelog, made from the files of
// the repository that the console shows too. The order of the pages stands in
// docs/guide/usage.md and docs/internals/internals.md. The guide and the
// changelog are in both languages, the technical reference in English.
import { join, posix } from 'node:path';
import type { Assets } from './assets.ts';
import { sectionsOf } from './changelog.ts';
import { escapeHtml, rootOf } from './html.ts';
import { icons } from './icons.ts';
import { render, type Rendered, type Section } from './markdown.ts';
import { en, REPOSITORY, zh, type Text } from './text.ts';

export interface DocPage {
  kind: 'guide' | 'reference' | 'changelog';
  text: Text;
  path: string;
  /** Where the same page is in the other language, if it has one. */
  other?: string;
  title: string;
  description: string;
  diagrams: boolean;
  render(assets: Assets): string;
}

/** `english` is the page that has the names of the sections. */
interface Entry { file: string; path: string; name: string; group: string; description: string; english?: Entry }

const REFERENCE = 'docs/internals/internals.md';
/** Where each language has its documents. */
const EDITIONS = [
  { text: en, guide: 'docs/guide/usage.md', changelog: 'CHANGELOG.md' },
  { text: zh, guide: 'docs/guide/zh/usage.md', changelog: 'CHANGELOG.zh.md' },
];
const isChangelog = (file: string) => EDITIONS.find(({ changelog }) => changelog === file);

export async function docPages(repo: string): Promise<DocPage[]> {
  const read = (file: string) => Bun.file(join(repo, file)).text();
  const index = async (text: Text, file: string, path: string, group: string, about: string): Promise<Entry[]> => [
    { file, path, name: text.doc.overview, group, description: about },
    ...listed(await read(file), file, path, group),
  ];
  const guides = await Promise.all(EDITIONS.map(({ text, guide }) => index(text, guide, `${text.path}docs/`, '', text.doc.about.guide)));
  const reference = await index(en, REFERENCE, 'docs/internals/', en.footer.reference, en.doc.about.reference);
  for (const entry of guides[1]) entry.english = guides[0].find((e) => posix.basename(e.file) === posix.basename(entry.file));
  const paths = new Map([...guides.flat(), ...reference].map((e) => [e.file, e.path]));

  return Promise.all([...guides, reference].flatMap((list, at) => list.map(async (entry): Promise<DocPage> => {
    const text = EDITIONS[at]?.text ?? en;
    const source = await read(entry.file);
    const names = entry.english && render(await read(entry.english.file), { file: entry.english.file, text: en, pageOf: () => '', pictureOf: () => '' }).ids;
    const rendered = (assets?: Assets) => render(source, {
      file: entry.file, text, names,
      pageOf: (file) => {
        const changelog = isChangelog(file);
        if (changelog) return `${rootOf(entry.path)}${changelog.text.path}changelog/`;
        return paths.has(file) ? rootOf(entry.path) + paths.get(file) : undefined;
      },
      pictureOf: (file) => assets?.url(file, rootOf(entry.path)) ?? '',
    });
    const { title, diagrams } = rendered();
    const pages = at === 0 ? [...list, ...reference] : at === 2 ? [...guides[0], ...reference] : list;
    return {
      kind: at < 2 ? 'guide' : 'reference', text,
      path: entry.path, title, description: entry.description, diagrams,
      other: entry.english?.path ?? guides[1].find((e) => e.english === entry)?.path,
      render: (assets) => docBody(text, entry, pages, rendered(assets)),
    };
  })));
}

/** The pages that a "Reading Order" lists, by its headings. */
function listed(source: string, file: string, folder: string, group: string): Entry[] {
  const order = /^## (?:Reading Order|阅读顺序)$([\s\S]*?)(?=^## )/m.exec(source.replace(/<!--[\s\S]*?-->/g, ''))?.[1] ?? '';
  const entries: Entry[] = [];
  for (const line of order.split('\n')) {
    const heading = /^### (.+)/.exec(line);
    if (heading) group = heading[1];
    const link = /^(?:-|\d+\.) \[([^\]]+)\]\(([\w-]+)\.md\)[.:。]?\s*(.*)/.exec(line);
    if (link) entries.push({ file: posix.join(posix.dirname(file), `${link[2]}.md`), path: `${folder}${link[2]}/`, name: link[1], group, description: link[3].replace(/^./, (c) => c.toUpperCase()) });
  }
  if (entries.length === 0) throw new Error(`${file} lists no pages under "Reading Order"`);
  return entries;
}

function docBody(text: Text, entry: Entry, entries: Entry[], { html, sections }: Rendered): string {
  const root = rootOf(entry.path);
  const at = entries.indexOf(entry);
  const next = entries[at + 1];
  const before = entries[at - 1];
  const step = (to: Entry | undefined, word: string) => (to ? `<a href="${root}${to.path}"><small>${word}</small> ${escapeHtml(to.name === text.doc.overview ? to.group || text.nav.guide : to.name)}</a>` : '<span></span>');
  return `<div class="wide doc">
${pageList(text, entry, entries, root)}
<article class="prose">
${html}
<nav class="steps" aria-label="${text.doc.nextPages}">${step(before, text.doc.previous)}${step(next, text.doc.next)}</nav>
<p class="source"><a href="${REPOSITORY}/blob/main/${entry.file}">${text.doc.source}</a></p>
</article>
${contents(sections, text.doc.contents)}
</div>`;
}

function pageList(text: Text, entry: Entry, entries: Entry[], root: string): string {
  const groups = Map.groupBy(entries, (e) => e.group);
  const list = [...groups].map(([group, pages]) => `${group ? `<h2>${escapeHtml(group)}</h2>` : ''}<ul>${pages.map((e) => `<li><a href="${root}${e.path}"${e === entry ? ' aria-current="page"' : ''}>${escapeHtml(e.name)}</a></li>`).join('')}</ul>`).join('\n');
  // Open where there is room beside the text, and one line where there is not.
  return `<details class="pages" data-pages><summary>${text.doc.allPages}</summary><nav aria-label="${text.doc.pages}">${list}</nav></details>`;
}

function contents(sections: Section[], name: string): string {
  if (sections.length < 2) return '<div></div>';
  return `<nav class="contents" aria-label="${name}" data-contents><h2>${name}</h2><ul>${sections.map((s) => `<li class="level-${s.level}"><a href="#${s.id}">${escapeHtml(s.title)}</a></li>`).join('')}</ul></nav>`;
}

export const changelogPages = (repo: string): Promise<DocPage[]> => Promise.all(EDITIONS.map(async ({ text, guide, changelog: file }) => {
  const path = `${text.path}changelog/`;
  const root = rootOf(path);
  const [source, english] = await Promise.all([file, EDITIONS[0].changelog].map((name) => Bun.file(join(repo, name)).text()));
  const versions = sectionsOf(source, english).filter(({ heading }) => heading.startsWith('v')).map(({ heading, body }) => {
    const [version, date] = heading.split(' - ');
    const { html } = render(body, {
      file, text, pictureOf: () => '',
      pageOf: (to) => (posix.dirname(to) === posix.dirname(guide) && to.endsWith('.md') ? `${root}${text.path}docs/${posix.basename(to, '.md')}/` : undefined),
    });
    // The headings of a version repeat, so they cannot name a section.
    return { version: version.trim(), date: date?.trim() ?? '', html: html.replace(/(<h\d) id="[^"]*"/g, '$1') };
  });
  const body = `<div class="wide doc doc--changelog">
<article class="prose">
<h1>${text.nav.changelog}</h1>
${versions.map((v, i) => `<section><h2 id="${v.version}">${v.version} <small>${v.date}</small></h2>
${i === 0 ? `<p class="source"><a href="${REPOSITORY}/releases/tag/${v.version}">${text.doc.download(v.version)}${icons.arrow}</a></p>\n` : ''}${v.html}</section>`).join('\n')}
</article>
${contents(versions.map((v) => ({ id: v.version, title: v.version, level: 2 })), text.doc.versions)}
</div>`;
  const other = EDITIONS.find((edition) => edition.text !== text)!.text;
  return { kind: 'changelog' as const, text, path, other: `${other.path}changelog/`, title: text.nav.changelog, description: text.doc.about.changelog, diagrams: false, render: () => body };
}));
