import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const fontsCss = readFileSync(resolve(root, 'src/styles/fonts.css'), 'utf8');

describe('font loading', () => {
  it('serves its faces as WOFF2 with font-display: block', () => {
    expect(fontsCss).toContain("url('/fonts/inter-400.woff2') format('woff2')");
    expect(fontsCss).toContain("url('/fonts/instrument-serif-italic.woff2') format('woff2')");
    expect(fontsCss).toContain('font-display: block;');
    expect(fontsCss).not.toContain("format('truetype')");
  });

  it('ships the faces that the styles name, and no other', () => {
    const named = [...fontsCss.matchAll(/url\('\/fonts\/([^']+)'\)/g)].map((m) => m[1]).sort();
    expect(readdirSync(resolve(root, 'public/fonts')).sort()).toEqual(named);
  });
});
