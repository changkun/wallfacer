import { describe, it, expect } from 'vitest';
import { mentionQueryAt, filterMentionFiles } from './mentions';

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

describe('filterMentionFiles', () => {
  const files = ['src/README.md', 'src/app.js', 'docs/readme-extra.md', 'specs/plan.md'];
  it('empty query returns all (capped)', () => {
    expect(filterMentionFiles(files, '')).toHaveLength(4);
  });
  it('ranks basename-prefix matches above path-substring matches', () => {
    const data = ['src/app.js', 'docs/the-app.md', 'lib/readme.md'];
    const r = filterMentionFiles(data, 'app');
    expect(r[0]).toBe('src/app.js'); // basename "app.js" starts with "app" (score 3)
    expect(r).toContain('docs/the-app.md'); // basename substring (score 2)
    expect(r).not.toContain('lib/readme.md');
  });
  it('respects the limit', () => {
    expect(filterMentionFiles(files, '', 2)).toHaveLength(2);
  });
});
