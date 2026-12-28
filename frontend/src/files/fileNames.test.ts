import { describe, it, expect } from 'vitest';
import { bestNames, placesOf } from './fileNames';

describe('the names for a few letters', () => {
  const files = ['src/README.md', 'src/app.js', 'docs/readme-extra.md', 'specs/plan.md'];
  it('empty query returns all (capped)', () => {
    expect(bestNames(files, '')).toHaveLength(4);
  });
  it('ranks basename-prefix matches above path-substring matches', () => {
    const data = ['src/app.js', 'docs/the-app.md', 'lib/readme.md'];
    const r = bestNames(data, 'app');
    expect(r[0]).toBe('src/app.js'); // basename "app.js" starts with "app" (score 3)
    expect(r).toContain('docs/the-app.md'); // basename substring (score 2)
    expect(r).not.toContain('lib/readme.md');
  });
  it('respects the limit', () => {
    expect(bestNames(files, '', 2)).toHaveLength(2);
  });
});

describe('the places of a name', () => {
  it('are in the folder of that name, or in each of them', () => {
    expect(placesOf('app/src/a.ts', ['/w/app', '/w/lib'])).toEqual([{ folder: '/w/app', path: '/w/app/src/a.ts' }]);
    expect(placesOf('app/a.ts', ['/x/app', '/w/app']).map((p) => p.path)).toEqual(['/x/app/a.ts', '/w/app/a.ts']);
  });
});
