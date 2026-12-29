import { describe, it, expect } from 'vitest';
import { parseFilter, passes, tagFilter } from './taskFilter';

const matchesTaskFilter = (task: Parameters<typeof passes>[0], text: string) => passes(task, parseFilter(text));

const t = {
  id: 'abc12345-0000',
  title: 'Fix login timeout',
  prompt: 'The login flow times out after 30s under load',
  tags: ['bug', 'priority:high'],
};

describe('matchesTaskFilter', () => {
  it('empty query matches everything', () => {
    expect(matchesTaskFilter(t, '')).toBe(true);
    expect(matchesTaskFilter(t, '   ')).toBe(true);
  });

  it('single text token substring-matches title/prompt/tags', () => {
    expect(matchesTaskFilter(t, 'login')).toBe(true);   // title + prompt
    expect(matchesTaskFilter(t, 'load')).toBe(true);    // prompt only
    expect(matchesTaskFilter(t, 'bug')).toBe(true);     // tag text
    expect(matchesTaskFilter(t, 'nope')).toBe(false);
  });

  it('a text of up to three letters begins a word', () => {
    expect(matchesTaskFilter(t, 'lo')).toBe(true);
    expect(matchesTaskFilter(t, 'hi')).toBe(true);     // after the colon of a tag
    expect(matchesTaskFilter(t, 'me')).toBe(false);    // in "timeout"
  });

  it('multiple text tokens are AND-ed', () => {
    expect(matchesTaskFilter(t, 'login timeout')).toBe(true);
    expect(matchesTaskFilter(t, 'login missing')).toBe(false); // one token fails
  });

  it('#tag token requires exact tag membership', () => {
    expect(matchesTaskFilter(t, '#bug')).toBe(true);
    expect(matchesTaskFilter(t, '#priority:high')).toBe(true);
    expect(matchesTaskFilter(t, '#feature')).toBe(false);
    expect(matchesTaskFilter(t, '#bu')).toBe(false); // not a prefix match, exact only
  });

  it('multiple #tag tokens all required (AND)', () => {
    expect(matchesTaskFilter(t, '#bug #priority:high')).toBe(true);
    expect(matchesTaskFilter(t, '#bug #wontfix')).toBe(false);
  });

  it('mixes tag and text tokens', () => {
    expect(matchesTaskFilter(t, '#bug login')).toBe(true);
    expect(matchesTaskFilter(t, '#bug login zzz')).toBe(false);  // text token fails
    expect(matchesTaskFilter(t, '#feature login')).toBe(false);  // tag fails
  });

  it('matches an id prefix', () => {
    expect(matchesTaskFilter(t, 'abc123')).toBe(true);
    expect(matchesTaskFilter(t, '12345')).toBe(false); // prefix only, not mid-id
  });

  it('is case-insensitive', () => {
    expect(matchesTaskFilter(t, 'LOGIN')).toBe(true);
    expect(matchesTaskFilter(t, '#BUG')).toBe(true);
  });

  it('finds a tag with a space in it, as the text for one tag writes it', () => {
    const task = { ...t, tags: ['Needs review'] };
    expect(tagFilter('Needs review')).toBe('#"needs review"');
    expect(matchesTaskFilter(task, tagFilter('Needs review'))).toBe(true);
    expect(matchesTaskFilter(t, tagFilter('Needs review'))).toBe(false);
    expect(tagFilter('bug')).toBe('#bug');
  });
});
