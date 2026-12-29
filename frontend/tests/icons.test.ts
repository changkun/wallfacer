import { expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';

const root = process.cwd();

it('ships the pictures that the page and the console name, and no other', () => {
  const sources = readdirSync(resolve(root, 'src'), { recursive: true, encoding: 'utf8' }).filter((f) => /\.(vue|ts)$/.test(f) && !f.endsWith('.test.ts'));
  const text = ['index.html', ...sources.map((f) => join('src', f))].map((f) => readFileSync(resolve(root, f), 'utf8')).join('\n');
  const named = new Set([...text.matchAll(/["'(]\/static\/([\w-]+\.png)/g)].map((m) => m[1]));
  expect(readdirSync(resolve(root, 'public/static')).filter((f) => f.endsWith('.png')).sort()).toEqual([...named].sort());
});
