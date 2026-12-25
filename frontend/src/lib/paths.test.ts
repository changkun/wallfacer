import { describe, expect, it } from 'vitest';
import { basename, parentOf, trail } from './paths';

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

  it('lists the folders on the way', () => {
    expect(trail('/Users/me')).toEqual([
      { label: '/', path: '/' }, { label: 'Users', path: '/Users' }, { label: 'me', path: '/Users/me' },
    ]);
    expect(trail('C:\\Users').map((s) => s.label)).toEqual(['C:', 'Users']);
  });
});

describe('basename', () => {
  it('returns the last path segment', () => {
    expect(basename('/Users/changkun/dev/latere.ai/wallfacer')).toBe('wallfacer');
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
