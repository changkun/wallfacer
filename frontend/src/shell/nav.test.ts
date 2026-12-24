import { describe, expect, it } from 'vitest';
import { pageOf } from './nav';

describe('pageOf', () => {
  it('names the page of an address', () => {
    expect(pageOf('/board')?.label).toBe('Board');
    expect(pageOf('/docs/guide/usage')?.label).toBe('Docs');
  });

  it('names no page for an address nobody has', () => {
    expect(pageOf('/nope')).toBeUndefined();
    expect(pageOf('/boards')).toBeUndefined();
  });
});
