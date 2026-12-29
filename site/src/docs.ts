// The guide, the technical reference and the changelog, made from the files of
// the repository that the console shows too. The order of the pages stands in
// docs/guide/usage.md and docs/internals/internals.md.
import { join, posix } from 'node:path';
import type { Assets } from './assets.ts';
import { escapeHtml, rootOf } from './html.ts';
import { icons } from './icons.ts';
import { render, type Rendered, type Section } from './markdown.ts';
import { REPOSITORY } from './text.ts';

export interface DocPage {
  kind: 'guide' | 'reference' | 'changelog';
  path: string;
  title: string;
  description: string;
  diagrams: boolean;
  render(all: DocPage[], assets: Assets): string;
}

interface Entry { file: string; path: string; name: string; group: string; description: string }

const GUIDE = 'docs/guide/usage.md';
const REFERENCE = 'docs/internals/internals.md';

export async function docPages(repo: string): Promise<DocPage[]> {
  const read = (file: string) => Bun.file(join(repo, file)).text();
  const guide = [
    { file: GUIDE, path: 'docs/', name: 'Overview', group: '', description: 'How to use Wallfacer: the pages of the guide in the order to read them, and the usual ways to work.' },
    ...listed(await read(GUIDE), GUIDE, 'docs/', ''),
  ];
  const reference = [
    { file: REFERENCE, path: 'docs/internals/', name: 'Overview', group: 'Technical reference', description: 'How Wallfacer is built, for people who change it.' },
    ...listed(await read(REFERENCE), REFERENCE, 'docs/internals/', 'Technical reference'),
  ];
  const entries = [...guide, ...reference];
  const paths = new Map(entries.map((e) => [e.file, e.path]));

  return Promise.all(entries.map(async (entry): Promise<DocPage> => {
    const source = await read(entry.file);
    const rendered = (assets?: Assets) => render(source, {
      file: entry.file,
      pageOf: (file) => (file === 'CHANGELOG.md' ? `${rootOf(entry.path)}changelog/` : paths.has(file) ? rootOf(entry.path) + paths.get(file) : undefined),
      pictureOf: (name) => assets?.url(name, rootOf(entry.path)) ?? '',
    });
    const { title, diagrams } = rendered();
    return {
      kind: guide.includes(entry) ? 'guide' : 'reference',
      path: entry.path, title, description: entry.description, diagrams,
      render: (_, assets) => docBody(entry, entries, rendered(assets)),
    };
  }));
}

/** The pages that a "Reading Order" lists, by its headings. */
function listed(source: string, file: string, folder: string, group: string): Entry[] {
  const order = /^## Reading Order$([\s\S]*?)(?=^## )/m.exec(source.replace(/<!--[\s\S]*?-->/g, ''))?.[1] ?? '';
  const entries: Entry[] = [];
  for (const line of order.split('\n')) {
    const heading = /^### (.+)/.exec(line);
    if (heading) group = heading[1];
    const link = /^(?:-|\d+\.) \[([^\]]+)\]\(([\w-]+)\.md\)[.:]?\s*(.*)/.exec(line);
    if (link) entries.push({ file: posix.join(posix.dirname(file), `${link[2]}.md`), path: `${folder}${link[2]}/`, name: link[1], group, description: link[3].replace(/^./, (c) => c.toUpperCase()) });
  }
  if (entries.length === 0) throw new Error(`${file} lists no pages under "Reading Order"`);
  return entries;
}

function docBody(entry: Entry, entries: Entry[], { html, sections }: Rendered): string {
  const root = rootOf(entry.path);
  const at = entries.indexOf(entry);
  const next = entries[at + 1];
  const before = entries[at - 1];
  const step = (to: Entry | undefined, word: string) => (to ? `<a href="${root}${to.path}"><small>${word}</small> ${escapeHtml(to.name === 'Overview' ? to.group || 'Guide' : to.name)}</a>` : '<span></span>');
  return `<div class="wide doc">
${pageList(entry, entries, root)}
<article class="prose">
${html}
<nav class="steps" aria-label="Next pages">${step(before, 'Previous')}${step(next, 'Next')}</nav>
<p class="source"><a href="${REPOSITORY}/blob/main/${entry.file}">This page on GitHub</a></p>
</article>
${contents(sections, 'On this page')}
</div>`;
}

function pageList(entry: Entry, entries: Entry[], root: string): string {
  const groups = Map.groupBy(entries, (e) => e.group);
  const list = [...groups].map(([group, pages]) => `${group ? `<h2>${escapeHtml(group)}</h2>` : ''}<ul>${pages.map((e) => `<li><a href="${root}${e.path}"${e === entry ? ' aria-current="page"' : ''}>${escapeHtml(e.name)}</a></li>`).join('')}</ul>`).join('\n');
  // Open where there is room beside the text, and one line where there is not.
  return `<details class="pages" data-pages><summary>All pages</summary><nav aria-label="Pages">${list}</nav></details>`;
}

function contents(sections: Section[], name: string): string {
  if (sections.length < 2) return '<div></div>';
  return `<nav class="contents" aria-label="${name}" data-contents><h2>${name}</h2><ul>${sections.map((s) => `<li class="level-${s.level}"><a href="#${s.id}">${escapeHtml(s.title)}</a></li>`).join('')}</ul></nav>`;
}

export async function changelogPage(repo: string): Promise<DocPage> {
  const path = 'changelog/';
  const root = rootOf(path);
  const source = await Bun.file(join(repo, 'CHANGELOG.md')).text();
  const versions = source.split(/^## /m).slice(1).filter((part) => part.startsWith('v')).map((part) => {
    const [heading, ...body] = part.split('\n');
    const [version, date] = heading.split(' - ');
    const { html } = render(body.join('\n'), {
      file: 'CHANGELOG.md', pictureOf: () => '',
      pageOf: (file) => /^docs\/guide\/[\w-]+\.md$/.test(file) ? `${root}docs/${posix.basename(file, '.md')}/` : undefined,
    });
    // The headings of a version repeat, so they cannot name a section.
    return { version: version.trim(), date: date?.trim() ?? '', html: html.replace(/(<h\d) id="[^"]*"/g, '$1') };
  });
  const body = `<div class="wide doc doc--changelog">
<article class="prose">
<h1>Changelog</h1>
${versions.map((v, i) => `<section><h2 id="${v.version}">${v.version} <small>${v.date}</small></h2>
${i === 0 ? `<p class="source"><a href="${REPOSITORY}/releases/tag/${v.version}">Download ${v.version}${icons.arrow}</a></p>\n` : ''}${v.html}</section>`).join('\n')}
</article>
${contents(versions.map((v) => ({ id: v.version, title: v.version, level: 2 })), 'Versions')}
</div>`;
  return { kind: 'changelog', path, title: 'Changelog', description: 'What changed in each version of Wallfacer.', diagrams: false, render: () => body };
}
