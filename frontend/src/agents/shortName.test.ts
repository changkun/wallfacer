import { expect, test } from 'vitest';
import { shortNameFor } from './shortName';

test('a short name is made from the title and is not one that exists', () => {
  expect(shortNameFor('Implement (copy)', new Set(), 'workflow')).toBe('implement-copy');
  expect(shortNameFor('Prüfer für Émile', new Set(), 'agent')).toBe('prufer-fur-emile');
  expect(shortNameFor('Scout', new Set(['scout', 'scout-2']), 'agent')).toBe('scout-3');
  const long = 'a very long title that goes on and on and does not end';
  const second = shortNameFor(long, new Set([shortNameFor(long, new Set(), 'agent')]), 'agent');
  expect(second).toMatch(/^[a-z0-9][a-z0-9-]{0,37}-2$/);
});

test('a title without letters that a short name can have gives one all the same', () => {
  expect(shortNameFor('审查', new Set(), 'agent')).toBe('agent');
  expect(shortNameFor('审查', new Set(['workflow']), 'workflow')).toBe('workflow-2');
});
