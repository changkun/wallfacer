// The Markdown of the documents as HTML. Links between the files become links
// between the pages, a link to any other file of the repository leads to it on
// GitHub, and the sections get the names that the console gives them.
import hljs from 'highlight.js/lib/common';
import MarkdownIt from 'markdown-it';
import { posix } from 'node:path';
import { escapeHtml } from './html.ts';
import { icons } from './icons.ts';
import { REPOSITORY, type Text } from './text.ts';

export interface Section { id: string; title: string; level: number }

/** `ids` are the names of all headings, in their order. */
export interface Rendered { html: string; title: string; sections: Section[]; ids: string[]; diagrams: boolean }

interface Environment {
  /** The file in the repository, such as `docs/guide/board.md`. */
  file: string;
  text: Text;
  /** Names for the headings, in their order: those of the English page, so that a link leads to the same section in each language. */
  names?: string[];
  /** The page of a file of the repository, if it has one, from the present page. */
  pageOf: (file: string) => string | undefined;
  pictureOf: (name: string) => string;
  sections: Section[];
  taken: Map<string, number>;
  diagrams: boolean;
}

const md = new MarkdownIt({
  html: false,
  linkify: true,
  highlight: (code, language) => (hljs.getLanguage(language) ? hljs.highlight(code, { language }).value : escapeHtml(code)),
});

/** Where the files of the repository are read on GitHub. */
const FILES = `${REPOSITORY}/blob/main/`;

/** The name of a section, by the rule of `renderDocument` in the console. */
const slug = (title: string) => title.toLowerCase().replace(/[^\w\s-]/g, '').replace(/\s+/g, '-').replace(/-+/g, '-').trim();

// Names like install.sh are files, although they look like addresses.
md.linkify.set({ fuzzyLink: false, fuzzyEmail: false });

md.core.ruler.push('sections', (state) => {
  const env = state.env as Environment;
  state.tokens.forEach((token, i) => {
    if (token.type !== 'heading_open') return;
    const title = (state.tokens[i + 1].children ?? []).map((t) => (t.type === 'text' || t.type === 'code_inline' ? t.content : '')).join('');
    const name = slug(title);
    const times = env.taken.get(name) ?? 0;
    env.taken.set(name, times + 1);
    const id = env.names?.[env.sections.length] ?? (times ? `${name}-${times}` : name);
    token.attrSet('id', id);
    env.sections.push({ id, title, level: Number(token.tag[1]) });
  });
});

const fence = md.renderer.rules.fence!;
md.renderer.rules.fence = (tokens, i, options, env: Environment, self) => {
  if (tokens[i].info.trim() !== 'mermaid') return fence(tokens, i, options, env, self);
  env.diagrams = true;
  return `<button class="diagram" type="button" data-zoom aria-label="${env.text.doc.diagram}"><pre>${escapeHtml(tokens[i].content)}</pre></button>\n`;
};

// A short piece of code, such as a flag, stays in one line.
md.renderer.rules.code_inline = (tokens, i) =>
  `<code${tokens[i].content.length <= 24 ? ' class="whole"' : ''}>${escapeHtml(tokens[i].content)}</code>`;

md.renderer.rules.link_open = (tokens, i, options, env: Environment, self) => {
  const href = tokens[i].attrGet('href') ?? '';
  // The changelog names a file by its address, because the notes of a release are read on GitHub too.
  if (href.startsWith(FILES)) tokens[i].attrSet('href', place(href.slice(FILES.length), { ...env, file: '' }));
  else if (!/^[a-z]+:|^#/i.test(href)) tokens[i].attrSet('href', place(href, env));
  return self.renderToken(tokens, i, options);
};

function place(href: string, env: Environment): string {
  const [address, section] = href.split('#');
  const file = posix.join(posix.dirname(env.file), address);
  const page = env.pageOf(file);
  if (page !== undefined) return page + (section ? `#${section}` : '');
  return `${FILES}${file}${section ? `#${section}` : ''}`;
}

// The pictures come in pairs, one for each theme: board.png and board-dark.png.
md.renderer.rules.image = (tokens, i, options, env: Environment, self) => {
  const name = posix.basename(tokens[i].attrGet('src') ?? '', '.png');
  return shot(name, self.renderInlineAsText(tokens[i].children ?? [], options, env), env);
};

/** A picture of the console in both themes, on a button that opens it large. */
function shot(name: string, alt: string, { pictureOf, text }: Environment): string {
  const folder = text.path ? `images/${text.path.slice(0, -1)}` : 'images';
  const one = (theme: string, file: string) => `<img class="on-${theme}" src="${pictureOf(file)}" alt="${escapeHtml(alt)}" width="1600" height="1000" loading="lazy">`;
  return `<button class="shot" type="button" data-zoom aria-label="${escapeHtml(text.doc.picture(alt))}">${one('light', `${folder}/${name}.png`)}${one('dark', `${folder}/${name}-dark.png`)}<span class="shot-hint">${icons.enlarge}</span></button>`;
}

md.renderer.rules.table_open = () => '<div class="table"><table>\n';
md.renderer.rules.table_close = () => '</table></div>\n';

export function render(source: string, where: Pick<Environment, 'file' | 'text' | 'names' | 'pageOf' | 'pictureOf'>): Rendered {
  const env: Environment = { ...where, sections: [], taken: new Map(), diagrams: false };
  const html = md.render(source.replace(/<!--[\s\S]*?-->/g, ''), env);
  const title = env.sections.find((s) => s.level === 1)?.title ?? '';
  return { html, title, sections: env.sections.filter((s) => s.level === 2 || s.level === 3), ids: env.sections.map((s) => s.id), diagrams: env.diagrams };
}
