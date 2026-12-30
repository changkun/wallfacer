// Writes the website into dist/: the start page in two languages, the guide,
// the technical reference and the changelog.
//
//   bun build.ts [--out <folder>]
//
// Every link inside the site is relative, so the folder can be served under any
// address. The build fails on a link or a section that leads nowhere.
import { mkdir, readdir, rm } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { Assets } from './src/assets.ts';
import { changelogPage, docPages, type DocPage } from './src/docs.ts';
import { landing } from './src/landing.ts';
import { deadLinks } from './src/links.ts';
import { ADDRESS, page } from './src/layout.ts';
import { en, zh } from './src/text.ts';

const here = import.meta.dir;
const repo = resolve(here, '..');

export async function build(out: string): Promise<Map<string, string>> {
  // The demo in it is built from frontend/, by `make site` and by serve.ts.
  for (const name of await readdir(out).catch(() => [])) if (name !== 'demo') await rm(join(out, name), { recursive: true, force: true });
  const assets = await Assets.collect(repo, out);

  const pages = new Map<string, string>();
  for (const text of [en, zh]) pages.set(text.path, landing(text, assets));
  const docs = await docPages(repo);
  for (const doc of [...docs, await changelogPage(repo)]) pages.set(doc.path, docPage(doc, docs, assets));

  const dead = deadLinks(pages, assets.published());
  if (dead.length > 0) throw new Error(`links that lead nowhere:\n  ${dead.join('\n  ')}`);

  for (const [path, html] of pages) await write(join(out, path, 'index.html'), html);
  await write(join(out, 'sitemap.xml'), sitemap([...pages.keys()]));
  return pages;
}

function docPage(doc: DocPage, all: DocPage[], assets: Assets): string {
  return page({ path: doc.path, title: `${doc.title} · Wallfacer`, description: doc.description, text: en, active: doc.kind, body: doc.render(all, assets), assets, diagrams: doc.diagrams });
}

function sitemap(paths: string[]): string {
  const urls = paths.map((path) => `  <url><loc>${ADDRESS}${path}</loc></url>`).join('\n');
  return `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls}\n</urlset>\n`;
}

async function write(file: string, content: string): Promise<void> {
  await mkdir(dirname(file), { recursive: true });
  await Bun.write(file, content);
}

if (import.meta.main) {
  const at = process.argv.indexOf('--out');
  const out = resolve(at > 0 ? process.argv[at + 1] : join(here, 'dist'));
  const pages = await build(out);
  console.log(`${pages.size} pages in ${out}`);
}
