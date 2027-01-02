import { describe, it, expect } from 'vitest';
import { escapeHtml } from './html';

describe('escapeHtml', () => {
  it('escapes every character that can break out of markup', () => {
    expect(escapeHtml(`<b>"a&b"</b>`)).toBe('&lt;b&gt;&quot;a&amp;b&quot;&lt;/b&gt;');
    expect(escapeHtml("it's")).toBe('it&#39;s');
  });

  it('escapes the ampersand first so entities are not double-built', () => {
    expect(escapeHtml('&lt;')).toBe('&amp;lt;');
  });

  // Both quotes are escaped, so that the result is safe in an attribute too.
  it('escapes quotes so the result is safe inside an attribute value', () => {
    const attr = `<img title="${escapeHtml('" onerror="alert(1)')}">`;
    expect(attr).not.toMatch(/onerror="/);
  });
});
