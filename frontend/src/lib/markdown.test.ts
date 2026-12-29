// @vitest-environment jsdom
// The sanitizer walks the document in a way that happy-dom does not support.
import { describe, expect, it } from 'vitest';
import { renderDocument, renderMarkdown } from './markdown';

const page = (html: string) => {
  const root = document.createElement('div');
  root.innerHTML = html;
  return root;
};

const ATTACKS = [
  '<img src=x onerror="alert(1)">',
  '<script>alert(1)</script>',
  '<svg onload="alert(1)"></svg>',
  '<a href="javascript:alert(1)">open</a>',
  '[open](javascript:alert(1))',
  '<iframe srcdoc="<script>alert(1)</script>"></iframe>',
  '![a](x" onerror="alert(1))',
  '```mermaid\n"><img src=x onerror=alert(1)>\n```',
];

function dangers(root: HTMLElement): string[] {
  return [...root.querySelectorAll('*')].flatMap((el) => [
    ...(['SCRIPT', 'IFRAME', 'OBJECT', 'EMBED', 'STYLE', 'FORM'].includes(el.tagName.toUpperCase()) ? [el.tagName] : []),
    ...[...el.attributes].filter((a) => a.name.startsWith('on') || /^\s*javascript:/i.test(a.value)).map((a) => `${el.tagName} ${a.name}`),
  ]);
}

describe('text from outside runs nothing in the page', () => {
  it.each(ATTACKS)('%s', (text) => {
    expect(dangers(page(renderMarkdown(text)))).toEqual([]);
    expect(dangers(page(renderDocument(text)))).toEqual([]);
  });
});

describe('what people and agents say', () => {
  it('shows HTML as it was written', () => {
    expect(page(renderMarkdown('A List<String> and a <br> tag')).textContent!.trim()).toBe('A List<String> and a <br> tag');
  });

  it('shows code in the colours of its language, and any other as it is', () => {
    const [go, other] = page(renderMarkdown('```go\nreturn "<b>"\n```\n\n```tally\nreturn "<b>"\n```')).querySelectorAll('pre');
    expect(go.querySelector('.hljs-keyword')!.textContent).toBe('return');
    expect(go.textContent).toBe('return "<b>"\n');
    expect(other.querySelector('span')).toBeNull();
    expect(other.textContent).toBe('return "<b>"\n');
  });

  it('keeps the underscores of a name in code, and makes words bold', () => {
    const root = page(renderMarkdown('- **__init__.py** exports it, __dirname and dates/__main__.py do not\n\n__Not now__ and **now**'));
    expect(root.querySelector('li')!.textContent).toBe('__init__.py exports it, __dirname and dates/__main__.py do not');
    expect([...root.querySelectorAll('strong')].map((e) => e.textContent)).toEqual(['__init__.py', 'Not now', 'now']);
  });

  it('loads no picture, and links to it instead', () => {
    const root = page(renderMarkdown('![the plan](https://example.com/a.png?secret=1)'));
    expect(root.querySelector('img')).toBeNull();
    expect(root.querySelector('a')!.textContent).toBe('the plan');
  });

  it('makes a link of a written address, and never of the name of a file', () => {
    const text = 'Read README.md, main.rs, //build.sh and git@github.com:a/b.git at https://example.com/a or <me@example.com>.';
    for (const render of [renderMarkdown, renderDocument]) {
      expect([...page(render(text)).querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual(['https://example.com/a', 'mailto:me@example.com']);
    }
  });

  it('opens a link to another site beside the console, and one inside it in place', () => {
    const [out, inside] = page(renderMarkdown('[a](https://example.com) [b](/plan)')).querySelectorAll('a');
    expect([out.target, out.rel]).toEqual(['_blank', 'noopener noreferrer']);
    expect(inside.target).toBe('');
  });

  it('gives headings no address, which another message on the page may have too', () => {
    expect(page(renderMarkdown('# Result')).querySelector('h1')!.id).toBe('');
  });

  it('marks the places in files, in code and as the address of a link', () => {
    const isPlace = (text: string) => /^[\w/ ]+\.go:\d+$/.test(text);
    const places = [...page(renderMarkdown('`a.go:1` [b](b.go:2) [`c.go:3`](my%20c.go:3) [d](x%FF) `<e>`', { isPlace })).querySelectorAll<HTMLElement>('[data-place]')];
    expect(places.map((p) => [p.dataset.place, p.getAttribute('href'), p.textContent])).toEqual([['a.go:1', '#', 'a.go:1'], ['b.go:2', '#', 'b'], ['my c.go:3', '#', 'c.go:3']]);
    expect(page(renderMarkdown('`a.go:1`')).querySelector('a')).toBeNull();
  });
});

describe('files', () => {
  it('keep the harmless part of their HTML', () => {
    const root = page(renderDocument('<details><summary>More</summary>\n\n**bold**\n\n</details>\n\nPress <kbd>K</kbd>'));
    expect(root.querySelector('details summary')!.textContent).toBe('More');
    expect(root.querySelector('details strong')!.textContent).toBe('bold');
    expect(root.querySelector('kbd')!.textContent).toBe('K');
  });

  it('keep the source of a diagram and the address of a heading', () => {
    const root = page(renderDocument('## The board\n\n```mermaid\ngraph TD; A-->B\n```'));
    expect(root.querySelector('h2')!.id).toBe('the-board');
    expect(root.querySelector('.mermaid-block .mermaid-src')!.textContent).toBe('graph TD; A-->B\n');
  });

  const lines = (text: string) =>
    [...page(renderDocument(text, { sourceLines: true })).querySelectorAll('[data-source-line]')]
      .map((el) => `${el.tagName.toLowerCase()} ${el.getAttribute('data-source-line')}`);

  it('lets only a diagram in a file show pictures of other websites', () => {
    const diagram = '```mermaid\ngraph TD; A-->B\n```';
    const pictures = (html: string) => page(html).querySelector<HTMLElement>('.mermaid-block')!.dataset.pictures;
    expect(pictures(renderDocument(diagram))).toBe('any');
    expect(pictures(renderMarkdown(`${diagram}\n\n<div class="mermaid-block" data-pictures="any"></div>`))).toBeUndefined();
  });

  it('name the line of every block, and of every item of a list', () => {
    expect(lines('# Title\n\nFirst.\n\n## Heading')).toEqual(['h1 1', 'p 3', 'h2 5']);
    expect(lines('- one\n- two\n- three')).toEqual(expect.arrayContaining(['li 1', 'li 2', 'li 3']));
    expect(renderDocument('# Title')).not.toContain('data-source-line');
  });

  const pictures = (text: string, baseDir?: string) =>
    [...page(renderDocument(text, { baseDir })).querySelectorAll('img')].map((img) => [img.getAttribute('src'), img.alt]);

  it('show a picture beside them once for each theme', () => {
    expect(pictures('![The board](images/board.png)', 'guide')).toEqual([
      ['/api/docs-asset/guide/images/board.png', 'The board'], ['/api/docs-asset/guide/images/board-dark.png', 'The board'],
    ]);
    expect(pictures('![x](./shots/a.webp)', 'guide/sub').map(([src]) => src)).toEqual([
      '/api/docs-asset/guide/sub/shots/a.webp', '/api/docs-asset/guide/sub/shots/a-dark.webp',
    ]);
  });

  it('ask for their pictures with the key of the server', () => {
    window.__WALLFACER__ = { ...window.__WALLFACER__, serverApiKey: 'k 1' } as typeof window.__WALLFACER__;
    try {
      expect(pictures('![x](a.png)', 'guide')[0][0]).toBe('/api/docs-asset/guide/a.png?token=k%201');
      expect(pictures('![e](https://example.com/a.png)')[0][0]).toBe('https://example.com/a.png');
    } finally {
      delete window.__WALLFACER__;
    }
  });

  it('show a picture with a full address as it is', () => {
    expect(pictures('![e](https://example.com/a.png)', 'guide')).toEqual([['https://example.com/a.png', 'e']]);
    expect(pictures('![a](/static/x.png)', 'guide')).toEqual([['/static/x.png', 'a']]);
  });
});
