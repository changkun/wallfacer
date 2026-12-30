import { describe, expect, it } from 'vitest';
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, join, normalize, resolve } from 'node:path';

// The console has one folder per screen or feature, and four folders under
// them all: api/ (the server), i18n/ (the language), lib/ (functions without a
// screen) and ui/ (the parts every screen is built from). Those know nothing of the features.
// What they may name besides themselves is a stylesheet of the whole console.
const src = resolve(process.cwd(), 'src');
const BASE = ['api', 'i18n', 'lib', 'ui'];

function files(folder: string): string[] {
  return readdirSync(join(src, folder), { recursive: true, encoding: 'utf8' })
    .filter((name) => /\.(ts|vue)$/.test(name) && !name.endsWith('.test.ts'))
    .map((name) => join(folder, name));
}

function imports(file: string): string[] {
  const text = readFileSync(join(src, file), 'utf8');
  return [...text.matchAll(/(?:from|import\()\s*['"](\.[^'"]+)['"]/g)].map((m) => normalize(join(dirname(file), m[1])));
}

describe('the folders of the console', () => {
  it.each(BASE.flatMap(files))('%s imports from no feature', (file) => {
    const outside = imports(file).filter((target) => ![...BASE, 'styles'].includes(target.split('/')[0]));
    expect(outside).toEqual([]);
  });
});
