import { posix } from 'node:path';

/**
 * The links of the pages that lead to no page, file or section of the site, as
 * "page: link". Pages are named by their path, such as `docs/board/`.
 */
export function deadLinks(pages: Map<string, string>, files: Set<string>): string[] {
  const sections = new Map([...pages].map(([path, html]) => [path, new Set([...html.matchAll(/\sid="([^"]+)"/g)].map((m) => m[1]))]));
  const dead: string[] = [];
  for (const [path, html] of pages) {
    for (const [, link] of html.matchAll(/\s(?:href|src|poster|data-src-[a-z-]+)="([^"]*)"/g)) {
      if (/^[a-z]+:/.test(link)) continue;
      const [address, section] = link.split('#');
      const target = address === '' ? path : posix.join('/', path, address).slice(1);
      const found = address === '' || pages.has(target) || files.has(target);
      if (!found || (section && !sections.get(target)?.has(section))) dead.push(`${path || 'start page'}: ${link}`);
    }
  }
  return dead;
}
