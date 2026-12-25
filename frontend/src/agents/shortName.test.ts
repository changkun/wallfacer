import { expect, test } from 'vitest';
import { isShortName, shortNameFor, shortNameProblem } from './shortName';

test('a short name is made from the title and is not one that exists', () => {
  expect(shortNameFor('Implement (copy)', new Set())).toBe('implement-copy');
  expect(shortNameFor('Prüfer für Émile', new Set())).toBe('prufer-fur-emile');
  expect(shortNameFor('Scout', new Set(['scout', 'scout-2']))).toBe('scout-3');
  expect(shortNameFor('审查', new Set())).toBe('');
  const long = 'a very long title that goes on and on and does not end';
  const second = shortNameFor(long, new Set([shortNameFor(long, new Set())]));
  expect(isShortName(second)).toBe(true);
  expect(second).toMatch(/-2$/);
});

test('what is wrong with a short name is said', () => {
  expect(shortNameProblem('', new Set())).toBe('Write a short name.');
  expect(shortNameProblem('My agent', new Set())).toMatch(/2 to 40 lower-case letters/);
  expect(shortNameProblem('scout', new Set(['scout']))).toBe('This short name is already in use.');
  expect(shortNameProblem('scout', new Set())).toBe('');
});
