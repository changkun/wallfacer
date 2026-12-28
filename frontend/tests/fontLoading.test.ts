import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { resolve } from 'node:path';

const root = process.cwd();
const fontsCss = readFileSync(resolve(root, 'src/styles/fonts.css'), 'utf8');

describe('font loading', () => {
  it('asks for the face before the styles do', () => {
    expect(readFileSync(resolve(root, 'index.html'), 'utf8')).toMatch(/<link rel="preload" href="\/fonts\/inter\.woff2" as="font"/);
  });

  it('ships the faces that the styles name, and no other', () => {
    const named = [...fontsCss.matchAll(/url\('\/fonts\/([^']+)'\)/g)].map((m) => m[1]).sort();
    expect(readdirSync(resolve(root, 'public/fonts')).sort()).toEqual(named);
  });
});
