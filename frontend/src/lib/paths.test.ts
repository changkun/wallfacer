import { describe, expect, it } from 'vitest';
import { basename, isPath, parentOf, placeIn, within } from './paths';

describe('paths', () => {
  it('goes up to the root and stops there', () => {
    expect(parentOf('/Users/me/dev')).toBe('/Users/me');
    expect(parentOf('/Users')).toBe('/');
    expect(parentOf('/')).toBe('');
  });

  it('goes up in a Windows path', () => {
    expect(parentOf('C:\\Users\\me')).toBe('C:\\Users');
    expect(parentOf('C:\\Users')).toBe('C:\\');
    expect(parentOf('C:\\')).toBe('');
  });

  it('are found in the name of a place', () => {
    const place = (text: string, folders = ['/w/app', '/w/lib']) => { const at = placeIn(text, folders); return at && `${at.path} ${at.line}`; };
    expect(place('cmd/main.go:12')).toBe('/w/app/cmd/main.go 12');
    expect(place('main.go:12-20')).toBe('/w/app/main.go 12');
    expect(place('/w/lib/a.ts:3:7')).toBe('/w/lib/a.ts 3');
    expect(place('C:\\w\\a.go:4', ['C:\\w'])).toBe('C:\\w\\a.go 4');
    for (const other of ['main.go', 'example.com:443', 'localhost:80', '127.0.0.1:80', 'v1.2:3', 'at main.go:12', '/etc/a.conf:1', 'http://a.go:80']) expect(place(other), other).toBeNull();
    expect(place('main.go:12', [])).toBeNull();
  });

  it('are told from a name', () => {
    for (const path of ['/srv', '~', '~/app', 'C:\\app', 'd:/app', '\\\\server\\share']) expect(isPath(path), path).toBe(true);
    for (const name of ['', 'app', 'app/web', '~app', 'C:', 'a:b']) expect(isPath(name), name).toBe(false);
  });
});

describe('basename', () => {
  it('returns the last path segment', () => {
    expect(basename('/home/ada/code/wallfacer')).toBe('wallfacer');
  });
  it('ignores trailing slashes', () => {
    expect(basename('/tmp/wf-playground/')).toBe('wf-playground');
  });
  it('returns the input when there is no separator', () => {
    expect(basename('oblivion')).toBe('oblivion');
  });
});

describe('basename on Windows paths', () => {
  it('splits on backslashes, which is how host paths arrive on Windows', () => {
    expect(basename('C:\\Users\\dev\\projects\\wallfacer')).toBe('wallfacer');
  });

  it('ignores trailing backslashes', () => {
    expect(basename('C:\\Users\\dev\\wallfacer\\\\')).toBe('wallfacer');
  });

  it('still handles posix paths', () => {
    expect(basename('/Users/dev/wallfacer')).toBe('wallfacer');
  });
});

describe('within', () => {
  it('reads a path from the folder of the workspace on', () => {
    expect(within('/work/app/cmd/main.go', ['/work/app'])).toEqual({ folder: '/work/app', path: '/work/app/cmd/main.go', label: 'cmd/main.go' });
    expect(within('C:\\work\\app\\main.go', ['C:\\work\\app'])?.label).toBe('main.go');
  });

  it('names the folder when there are several, and takes the innermost', () => {
    expect(within('/work/app/docs/a.md', ['/work/app', '/work/app/docs'])).toMatchObject({ folder: '/work/app/docs', label: 'docs/a.md' });
  });

  it('knows no file outside, and takes a relative path only when there is one folder', () => {
    expect(within('/etc/hosts', ['/work/app'])).toBeNull();
    expect(within('/work/apple/a.go', ['/work/app'])).toBeNull();
    expect(within('./main.go', ['/work/app'])).toEqual({ folder: '/work/app', path: '/work/app/main.go', label: 'main.go' });
    expect(within('main.go', ['/work/app', '/work/web'])).toBeNull();
  });
});
