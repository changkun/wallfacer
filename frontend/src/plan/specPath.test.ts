import { describe, expect, it } from 'vitest';
import { isFile, isOutside, shortened, specTarget } from './specPath';

it.each([
  ['src/cart.ts', true], ['.github/workflows/ci.yml', true], ['go.mod', true], ['src/cart/', false], ['src/cart', false], ['.github', false],
])('%s is a file: %s', (path, is) => expect(isFile(path)).toBe(is));

describe('a link in the text of a spec', () => {
  const from = 'specs/local/plan.md';
  it.each([
    ['other.md', 'specs/local/other.md'],
    ['./plan/child.md', 'specs/local/plan/child.md'],
    ['../shared/ui.md', 'specs/shared/ui.md'],
    ['specs/cloud/a.md', 'specs/cloud/a.md'],
    ['with%20space.md?plain=1', 'specs/local/with space.md'],
  ])('%s leads to %s', (href, path) => expect(specTarget(href, from)).toEqual({ path, heading: '' }));

  it('names the heading', () => expect(specTarget('other.md#open-questions', from)).toEqual({ path: 'specs/local/other.md', heading: 'open-questions' }));

  it.each([
    // From where the file is, to a spec that is in the archive and to others.
    ['other.md', 'specs/local/other.md'],
    ['../../cloud/a.md', 'specs/cloud/a.md'],
    ['../../../docs/a.md', 'docs/a.md'],
    // As it was written before the spec was archived.
    ['../cloud/a.md', 'specs/cloud/a.md'],
  ])('%s in an archived spec leads to %s', (href, path) => expect(specTarget(href, from, true)).toEqual({ path, heading: '' }));

  it('leads to an archived spec by the path it is known by', () => {
    expect(specTarget('../.archive/cloud/a.md#goal', from)).toEqual({ path: 'specs/cloud/a.md', heading: 'goal' });
  });

  it.each(['https://example.com/a.md', '#top', 'image.png', '/etc/a.md', '//host/a.md', '../../../out.md'])('%s is not one to a spec', (href) => {
    expect(specTarget(href, from)).toBeNull();
  });
});

it('knows a dependency outside the folder', () => {
  expect(['specs/a.md', '../other/specs/a.md', '/abs/a.md'].map(isOutside)).toEqual([false, true, true]);
});

describe('a path in a line', () => {
  it('stays whole when it fits', () => expect(shortened('frontend/src/plan/')).toBe('frontend/src/plan/'));
  it('loses its middle when it is long', () => {
    expect(shortened('frontend/src/components/plan/focused/SpecTreePanel.vue', 41)).toBe('frontend/…/plan/focused/SpecTreePanel.vue');
    expect(shortened('frontend/src/components/plan/focused/SpecTreePanel.vue', 30)).toBe('frontend/…/SpecTreePanel.vue');
  });
});
