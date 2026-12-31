import { describe, expect, it } from 'vitest';
import { comparison } from './compare.ts';

const asks = (...files: string[]) => ({ folders: new Set(files.map((f) => f.split('/')[1]!)), files: new Set(files) });
const page = () => new DOMParser().parseFromString(comparison('de', 'Deutsch', [
  { name: 'board', table: { 'Merge “{0}”': '„{0}“ zusammenführen', 'Search|place': 'Suche' } },
  { name: 'answers', table: { 'A <b> & more': 'Ein <b> & mehr' } },
], new Map([
  ['Merge “{0}”', asks('src/board/TaskCard.vue')], ['Search|place', asks('src/board/SearchBar.vue')],
  ['Not said yet', asks('src/chat/ChatWindow.vue')], ['Said in two places', asks('src/chat/ChatWindow.vue', 'src/board/TaskCard.vue')],
])), 'text/html');
const texts = (of: Element) => [...of.querySelectorAll('tr')].map((row) => [...row.children].map((cell) => cell.textContent));

describe('the page with the texts of a language beside the English ones', () => {
  it('has every text with its translation, its meaning and its place', () => {
    const { body } = page();
    expect(body.querySelector('h1')!.textContent).toBe('5 texts, English and Deutsch');
    expect(texts(body.querySelector('#board')!)).toEqual([['Merge “{0}”', '„{0}“ zusammenführen', 'board/TaskCard.vue'], ['Search place', 'Suche', 'board/SearchBar.vue']]);
    expect(texts(body.querySelector('#answers')!)).toEqual([['A <b> & more', 'Ein <b> & mehr', '']]);
  });

  it('shows what has no translation yet, in the table where it belongs', () => {
    const { body } = page();
    expect(texts(body.querySelector('#chat')!)).toEqual([['Not said yet', '', 'chat/ChatWindow.vue']]);
    expect(texts(body.querySelector('#shared')!)).toEqual([['Said in two places', '', 'chat/ChatWindow.vue']]);
    expect([...body.querySelectorAll('nav a')].map((a) => a.textContent)).toEqual(['In several places1', 'Board2', 'Chat1', 'Said by the server1']);
  });
});
