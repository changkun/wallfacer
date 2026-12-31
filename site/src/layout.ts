// The frame of every page: the head, the header and the footer.
import brand from '../../frontend/src/ui/brand.svg' with { type: 'text' };
import latere from './latere.svg' with { type: 'text' };
import type { Assets } from './assets.ts';
import { escapeHtml, rootOf } from './html.ts';
import { icons } from './icons.ts';
import { en, zh, REPOSITORY, type Text } from './text.ts';

/** Where the site is published. Only search engines and link previews need it. */
export const ADDRESS = 'https://changkun.de/tools/wallfacer/';

interface Page {
  /** The folder of the page from the start of the site, such as `docs/board/`. */
  path: string;
  /** The same page in the other language, if there is one. */
  other?: string;
  title: string;
  description: string;
  text: Text;
  active?: 'guide' | 'reference' | 'changelog';
  body: string;
  assets: Assets;
  diagrams?: boolean;
}

export function page({ path, other, title, description, text, active, body, assets, diagrams }: Page): string {
  const root = rootOf(path);
  const url = (name: string) => assets.url(name, root);
  const languages = other === undefined ? '' : [en, zh].map((t) => `<link rel="alternate" hreflang="${t.lang}" href="${ADDRESS}${t === text ? path : other}">`).join('\n');
  return `<!DOCTYPE html>
<html lang="${text.lang}" data-theme="light">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${escapeHtml(title)}</title>
<meta name="description" content="${escapeHtml(description)}">
<script>try{if(localStorage.getItem('theme')==='dark')document.documentElement.dataset.theme='dark'}catch{}document.documentElement.classList.add('js')</script>
<link rel="preload" href="${url('inter.woff2')}" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="${url('style.css')}">
<link rel="icon" type="image/png" href="${url('tab-light.png')}" media="(prefers-color-scheme: light)">
<link rel="icon" type="image/png" href="${url('tab-dark.png')}" media="(prefers-color-scheme: dark)">
<link rel="apple-touch-icon" href="${url('app-icon.png')}">
<link rel="canonical" href="${ADDRESS}${path}">
${languages}
<meta property="og:type" content="website">
<meta property="og:title" content="${escapeHtml(title)}">
<meta property="og:description" content="${escapeHtml(description)}">
<meta property="og:url" content="${ADDRESS}${path}">
${assets.has('card.png') ? `<meta property="og:image" content="${ADDRESS}${assets.url('card.png', '')}">\n<meta name="twitter:card" content="summary_large_image">` : ''}
<script type="module" src="${url('main.js')}"></script>
${diagrams ? `<script type="module" src="${url('diagrams.js')}"></script>` : ''}
</head>
<body>
<a class="skip" href="#content">${text.nav.skip}</a>
${header(text, root, other, active)}
<main id="content" tabindex="-1">
${body}
</main>
${footer(text, root)}
</body>
</html>
`;
}

function header(text: Text, root: string, other: string | undefined, active?: string): string {
  const here = (name: string) => (active === name ? ' aria-current="page"' : '');
  return `<header class="top"><div class="wide">
<div class="brand"><a href="${root}${text.path}"><span class="brand-mark" aria-hidden="true">${brand}</span>Wallfacer</a><a class="brand-by" href="https://latere.ai">by ${latere}</a></div>
<nav>
<a href="${root}${text.path}docs/"${here('guide')}>${text.nav.guide}</a>
<a class="roomy" href="${root}${text.path}changelog/"${here('changelog')}>${text.nav.changelog}</a>
<a href="${root}${other ?? text.other.path}" lang="${text === en ? zh.lang : en.lang}" title="${other === undefined ? text.other.start : text.other.label}">${text.other.name}</a>
<a class="square" href="${REPOSITORY}" aria-label="${text.nav.github}" title="${text.nav.github}">${icons.github}</a>
<button class="square" type="button" data-theme-button aria-label="${text.nav.theme}" title="${text.nav.theme}">${icons.moon}${icons.sun}</button>
</nav>
</div></header>`;
}

function footer(text: Text, root: string): string {
  const { footer: f } = text;
  return `<footer class="bottom"><div class="wide">
<p>${f.by} <a href="https://changkun.de">${f.author}</a></p>
<nav aria-label="Wallfacer">
<a href="${root}${text.path}docs/">${f.guide}</a>
<span><a href="${root}docs/internals/">${f.reference}</a>${text.english}</span>
<a href="${root}${text.path}changelog/">${f.changelog}</a>
<a href="${REPOSITORY}/releases">${f.releases}</a>
<a href="${REPOSITORY}">GitHub</a>
<a href="${REPOSITORY}/blob/main/LICENSE">${f.license}</a>
</nav>
</div></footer>`;
}
