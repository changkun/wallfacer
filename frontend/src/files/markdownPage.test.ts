// @vitest-environment jsdom
// The sanitizer walks the document in a way that happy-dom does not support.
import { expect, it } from 'vitest';
import { markdownPage } from './markdownPage';

function page(text: string, path = '/w/app/docs/guide.md') {
  const root = document.createElement('div');
  root.innerHTML = markdownPage(text, '/w/app', path);
  return root;
}
const links = (text: string, path?: string) => [...page(text, path).querySelectorAll('a')].map((a) => a.dataset.file ?? a.getAttribute('href'));

it('leads to the files that a file links to, from its own folder or from that of the repository on', () => {
  expect(links('[a](usage.md) [b](../main.go) [c](/LICENSE) [d](./a%20b.md#part) [e](sub/c.md?plain=1)')).toEqual([
    '/w/app/docs/usage.md', '/w/app/main.go', '/w/app/LICENSE', '/w/app/docs/a b.md', '/w/app/docs/sub/c.md',
  ]);
  expect(links('[up](../../../../etc/passwd)')).toEqual(['/w/app/etc/passwd']);
  expect(links('[next](b.md)', '/w/app/50% done#1/a.md')).toEqual(['/w/app/50% done#1/b.md']);
});

it('leaves the addresses that lead elsewhere', () => {
  expect(links('[a](https://example.com/x.md) [b](mailto:a@example.com) [c](#install) <a href="%zz">d</a>')).toEqual(['https://example.com/x.md', 'mailto:a@example.com', '#install', '%zz']);
});

it('asks for no picture of the repository by the address that the file has', () => {
  const root = page('![Logo](logo.png) ![Badge](https://example.com/b.svg)\n\n<picture><source srcset="dark.svg" media="(prefers-color-scheme: dark)"><img src="light.svg" alt="Both"></picture>');
  expect([...root.querySelectorAll('img')].map((i) => [i.alt, i.getAttribute('src'), i.dataset.file])).toEqual([
    ['Logo', null, '/w/app/docs/logo.png'], ['Badge', 'https://example.com/b.svg', undefined], ['Both', null, '/w/app/docs/light.svg'],
  ]);
  expect(root.querySelector('source')).toBeNull();
});

it('shows what tools read at the top of a file as it is written', () => {
  const root = page('---\ntitle: Usage\nstatus: draft\n---\n# Usage\n');
  expect([...root.children].map((el) => el.tagName)).toEqual(['PRE', 'H1']);
  expect(root.querySelector('pre')!.textContent).toBe('title: Usage\nstatus: draft\n');
  // A line in the text is no such thing.
  expect([...page('First\n\n---\n\nLast\n').children].map((el) => el.tagName)).toEqual(['P', 'HR', 'P']);
});
