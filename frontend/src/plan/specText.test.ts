import { describe, expect, it } from 'vitest';
import { specText, withoutTitle } from './specText';

describe('the text of a spec', () => {
  it.each([
    ['starts with the first line under the header', '---\ntitle: X\n---\n\n\n# Heading\n\nText.\n', '# Heading\n\nText.\n', 5],
    ['is the whole file when there is no header', '# Notes\n\n---\n\nMore.\n', '# Notes\n\n---\n\nMore.\n', 0],
    ['has the lines of a file written on Windows', '---\r\ntitle: X\r\n---\r\n\r\nOne\r\nTwo\r\n', 'One\nTwo\n', 4],
    ['keeps a rule that comes later', '---\ntitle: X\n---\nOne\n\n---\n\nTwo\n', 'One\n\n---\n\nTwo\n', 3],
    ['is empty when the file ends with its header', '---\ntitle: X\n---', '', 2],
  ])('%s', (_what, file, body, above) => expect(specText(file)).toEqual({ body, above, unclosed: false }));

  it('is shown whole when the header does not end', () => {
    expect(specText('---\ntitle: X\n\n# Heading\n')).toEqual({ body: '---\ntitle: X\n\n# Heading\n', above: 0, unclosed: true });
  });
});

describe('the text without its title', () => {
  it.each([
    ['# A\n\nText', '\n\nText'],
    ['# A\n\n---\n\nText', '\n\n\n\nText'],
    ['Text\n\n# B', 'Text\n\n# B'],
    ['## A\n\nText', '## A\n\nText'],
  ])('%j becomes %j', (body, rest) => {
    expect(withoutTitle(body)).toBe(rest);
  });
});
