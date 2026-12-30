// Markdown to HTML. What an agent, a repository or another person wrote is not
// to be trusted: the page holds the key of a server that starts programs on
// this computer. So the HTML that goes into the page is made here and nowhere
// else, in two ways:
//
//   - renderMarkdown is for what people and agents say: prompts, answers,
//     messages, comments. HTML in it is shown as it was written.
//   - renderDocument is for files, whose authors do use HTML. It keeps the
//     harmless part of it.
import MarkdownIt from 'markdown-it';
import anchor from 'markdown-it-anchor';
import DOMPurify from 'dompurify';
import { withAuthToken } from '../api/client';
import { CODE_NAME } from './codeNames';
import { highlightCode } from './highlight';
import { escapeHtml } from './html';

function markdown(html: boolean): MarkdownIt {
  const md = new MarkdownIt({ html, linkify: true, highlight: (code, name) => highlightCode(code, name) ?? '' });
  // Only an address that is written with its https:// is a link. README.md and main.rs look like
  // websites as well, and git@github.com like somebody's mail.
  md.linkify.set({ fuzzyLink: false, fuzzyEmail: false }).add('//', null);

  // A diagram is drawn later, from the source in the page; see ui/diagram/diagrams.ts. As in the
  // rest of the text, only one in a file loads pictures of other websites.
  const pictures = html ? ' data-pictures="any"' : '';
  const fence = md.renderer.rules.fence!;
  md.renderer.rules.fence = (tokens, i, options, env, self) => {
    if (tokens[i].info.trim() !== 'mermaid') return fence(tokens, i, options, env, self);
    return `<div class="mermaid-block"${pictures}><pre class="mermaid-src"><code>${escapeHtml(tokens[i].content)}</code></pre></div>\n`;
  };

  // A link that leaves the console opens beside it.
  md.renderer.rules.link_open = (tokens, i, options, _env, self) => {
    if (/^https?:/i.test(tokens[i].attrGet('href') ?? '')) {
      tokens[i].attrSet('target', '_blank');
      tokens[i].attrSet('rel', 'noopener noreferrer');
    }
    return self.renderToken(tokens, i, options);
  };
  return md;
}

const said = markdown(false);
const codeName = new RegExp(CODE_NAME, 'y');
said.inline.ruler.before('emphasis', 'code_name', (state, silent) => {
  codeName.lastIndex = state.pos;
  const [name] = codeName.exec(state.src) ?? [];
  if (!name) return false;
  if (!silent) state.pending += name;
  state.pos += name.length;
  return true;
});
// A picture is a link: loading it would tell its server what the agent put in
// the address.
said.renderer.rules.image = (tokens, i, options, env, self) => {
  const href = tokens[i].attrGet('src') ?? '';
  const name = self.renderInlineAsText(tokens[i].children ?? [], options, env) || href;
  return `<a href="${escapeHtml(href)}" target="_blank" rel="noopener noreferrer">${escapeHtml(name)}</a>`;
};

const files = markdown(true).use((md) => {
  // The rule after it leaves a heading alone that has a name.
  md.core.ruler.push('given_ids', ({ tokens, env }) => {
    const headings = tokens.filter((token) => token.type === 'heading_open');
    (env as DocumentOptions).ids?.slice(0, headings.length).forEach((id, i) => headings[i].attrSet('id', id));
  });
}).use(anchor, {
  permalink: false,
  slugify: (s: string) =>
    s.toLowerCase().replace(/[^\w\s-]/g, '').replace(/\s+/g, '-').replace(/-+/g, '-').trim(),
});

interface DocumentOptions {
  /** The folder of the docs that the file is in; its pictures are next to it. Those of any other file keep their address. */
  baseDir?: string;
  /** Names for its headings, in their order. A page in another language has those of the English one, so that a link leads to the same section in each. */
  ids?: string[];
  /**
   * Marks each block with the line it starts on, counted from 1, in
   * data-source-line. The comments on a spec find their place by it.
   */
  sourceLines?: boolean;
}

files.core.ruler.push('source_line', (state) => {
  if (!(state.env as DocumentOptions).sourceLines) return;
  // Blocks at every depth, so that an item of a list has a line of its own.
  for (const token of state.tokens) {
    if (token.map && token.type !== 'inline') token.attrSet('data-source-line', String(token.map[0] + 1));
  }
});

// The pictures of the docs come in pairs, one for each theme: board.png and
// board-dark.png. The stylesheet shows the one that fits.
const image = files.renderer.rules.image!;
files.renderer.rules.image = (tokens, i, options, env, self) => {
  const src = tokens[i].attrGet('src') ?? '';
  const { baseDir } = env as DocumentOptions;
  if (baseDir === undefined || /^(https?:)?\/\/|^\/|^data:/.test(src)) return image(tokens, i, options, env, self);
  const folder = baseDir.replace(/\/+$/, '');
  const name = src.replace(/^\.?\//, '');
  const alt = escapeHtml(self.renderInlineAsText(tokens[i].children ?? [], options, env));
  const one = (theme: 'light' | 'dark', path: string) => {
    // The browser asks for a picture itself, without the header that has the key.
    const address = escapeHtml(withAuthToken(`/api/docs-asset/${folder ? `${folder}/` : ''}${path}`));
    return `<img class="doc-shot__img doc-shot__img--${theme}" src="${address}" alt="${alt}" loading="lazy">`;
  };
  return `<span class="doc-shot">${one('light', name)}${one('dark', name.replace(/(\.[a-z0-9]+)$/i, '-dark$1'))}</span>`;
};

interface SaidOptions {
  /** The end of a line in a paragraph is one in the page as well. */
  lines?: boolean;
  /** Tells the names of places in files. Such a name in code, or as the address of a link, has it in data-place. */
  isPlace?: (text: string) => boolean;
}

said.renderer.rules.softbreak = (_tokens, _i, _options, env: SaidOptions) => (env.lines ? '<br>\n' : '\n');

const code = said.renderer.rules.code_inline!;
said.renderer.rules.code_inline = (tokens, i, options, env: SaidOptions, self) => {
  const { content } = tokens[i];
  const shown = code(tokens, i, options, env, self);
  if (tokens[i - 1]?.type === 'link_open' || !env.isPlace?.(content)) return shown;
  return `<a href="#" data-place="${escapeHtml(content)}">${shown}</a>`;
};
const linkOpen = said.renderer.rules.link_open!;
said.renderer.rules.link_open = (tokens, i, options, env: SaidOptions, self) => {
  const to = said.utils.lib.mdurl.decode(tokens[i].attrGet('href') ?? '');
  if (env.isPlace?.(to)) tokens[i].attrs = [['href', '#'], ['data-place', to]];
  return linkOpen(tokens, i, options, env, self);
};

/** What a person or an agent wrote, as HTML that is safe to put in the page. */
export function renderMarkdown(text: string, options: SaidOptions = {}): string {
  return said.render(text, options);
}

/** The names that the headings of a file get, in their order. */
export const headingIds = (text: string): string[] => files.parse(text, {}).filter((token) => token.type === 'heading_open').map((token) => token.attrGet('id') ?? '');

/** A file, as HTML that is safe to put in the page. */
export function renderDocument(text: string, options: DocumentOptions = {}): string {
  return DOMPurify.sanitize(files.render(text, options), { ADD_ATTR: ['target'], FORBID_TAGS: ['style', 'form'], FORBID_ATTR: ['style'] });
}
