import { effectScope } from 'vue';
import { beforeEach, expect, test } from 'vitest';
import { keptDrafts, type Drafts } from './drafts';

beforeEach(() => localStorage.clear());
const inTab = () => effectScope().run(() => keptDrafts('drafts', { text: '' }, (d) => !d.text))!;
/** A browser tells the other tabs of what one has stored. */
function write(tab: Drafts<{ text: string }>, id: string, text: string) {
  tab.keep(id, { text });
  window.dispatchEvent(new StorageEvent('storage', { key: 'drafts' }));
}

test('two tabs keep the drafts of each other', () => {
  const [one, two] = [inTab(), inTab()];
  write(one, 'a', 'in the first');
  write(two, 'b', 'in the second');
  expect([one, two, inTab()].map((tab) => [tab.of('a').text, tab.of('b').text])).toEqual(Array(3).fill(['in the first', 'in the second']));

  // What was sent in one does not come back from the other.
  write(one, 'a', '');
  write(two, 'b', 'more');
  expect([inTab().of('a').text, inTab().of('b').text]).toEqual(['', 'more']);
});
