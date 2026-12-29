import { expect, it } from 'vitest';
import { toggled } from './display';

it('has one more of the values, or one less, in the order of all', () => {
  expect(toggled(['a', 'c'], 'b', ['a', 'b', 'c'])).toEqual(['a', 'b', 'c']);
  expect(toggled(['a', 'c'], 'a', ['a', 'b', 'c'])).toEqual(['c']);
});
