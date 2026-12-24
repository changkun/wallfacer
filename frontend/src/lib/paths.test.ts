import { describe, expect, it } from 'vitest';
import { parentOf, trail } from './paths';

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
