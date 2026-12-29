import { describe, it, expect } from 'vitest';
import { bestNames, placesOf } from './fileNames';

describe('the names for a few letters', () => {
  const files = ['app/README.md', 'app/src/app.js', 'app/docs/the-app.md', 'app/src/routes/user.ts'];

  it('are all without any, up to the limit', () => {
    expect(bestNames(files, '')).toHaveLength(4);
    expect(bestNames(files, '', 2)).toHaveLength(2);
  });

  it('are those that begin with them, then those that have them, then those in such a folder', () => {
    expect(bestNames(files, 'app')).toEqual(['app/src/app.js', 'app/docs/the-app.md']);
    expect(bestNames([...files, 'app/user/index.ts'], 'user')).toEqual(['app/src/routes/user.ts', 'app/user/index.ts']);
    expect(bestNames(files, 'usts')).toEqual(['app/src/routes/user.ts']);
  });

  it('begin a word of the name or the path with up to three letters', () => {
    const code = ['app/src/useStore.ts', 'app/src/restore.go', 'app/docs/start.md'];
    expect(bestNames(code, 'st')).toEqual(['app/docs/start.md', 'app/src/useStore.ts']);
    expect(bestNames(code, 'go')).toEqual(['app/src/restore.go']);
    expect(bestNames(code, 'stor')).toEqual(['app/src/useStore.ts', 'app/src/restore.go']);
  });

  it('look at the folder of the workspace only for a text with a slash', () => {
    expect(bestNames(files, 'app/')).toHaveLength(4);
    expect(bestNames(files, 'app/src/')).toEqual(['app/src/app.js', 'app/src/routes/user.ts']);
    expect(bestNames(files, 'src/routes')).toEqual(['app/src/routes/user.ts']);
  });
});

describe('the places of a name', () => {
  it('are in the folder of that name, or in each of them', () => {
    expect(placesOf('app/src/a.ts', ['/w/app', '/w/lib'])).toEqual([{ folder: '/w/app', path: '/w/app/src/a.ts' }]);
    expect(placesOf('app/a.ts', ['/x/app', '/w/app']).map((p) => p.path)).toEqual(['/x/app/a.ts', '/w/app/a.ts']);
  });
});
