import { describe, it, expect } from 'vitest';
import { mentionQueryAt } from './mentions';

describe('mentionQueryAt', () => {
  it('detects @query at caret', () => {
    expect(mentionQueryAt('see @rea', 8)).toEqual({ query: 'rea', atIdx: 4 });
  });
  it('detects @ at start of text', () => {
    expect(mentionQueryAt('@foo', 4)).toEqual({ query: 'foo', atIdx: 0 });
  });
  it('returns null when @ is not preceded by whitespace', () => {
    expect(mentionQueryAt('email@x', 7)).toBeNull();
  });
  it('returns null when the query contains whitespace (mention ended)', () => {
    expect(mentionQueryAt('@foo bar', 8)).toBeNull();
  });
  it('returns null without an @', () => {
    expect(mentionQueryAt('hello', 5)).toBeNull();
  });
});
