import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick } from 'vue';
import type { Task } from '../api/types';
import { besideBar, withFoot } from '../../tests/foot';
import { control, field, fill, openWorkspace, press, serve, settle, show, stores, switched, textsIn, windowIs, wordsOf } from '../../tests/page';
import { aTask } from '../../tests/task';
import Topbar from '../shell/Topbar.vue';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useBoardStore } from './board';
import BoardPage from './BoardPage.vue';

const Page = { components: { BoardPage, Topbar }, template: '<Topbar /><BoardPage />' };

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  sessionStorage.clear();
  serve({});
  openWorkspace('one', ['/repo'], { automation: switched('autoimplement'), parallel_limit: 3 });
  windowIs(390);
});
const board = (tasks: Partial<Task>[], page: object = Page) => {
  useTaskStore().replace(tasks.map((t) => aTask({ title: `Task ${t.id}`, ...t })));
  return show(page, { pinia, at: '/board' });
};
const ALL: Partial<Task>[] = [
  { id: 'd1', status: 'done' }, { id: 'b1', position: 1 }, { id: 'b2', position: 2 }, { id: 'p', status: 'in_progress' }, { id: 'w', status: 'waiting' }, { id: 'f', status: 'failed' },
];
const bar = () => document.querySelector('header')!;
const parts = () => [...document.querySelectorAll<HTMLElement>('section[data-board-column]')];
const part = (name: string) => parts().find((p) => p.getAttribute('aria-label') === name)!;
const heads = () => parts().map((p) => wordsOf(p.querySelector('header')!));
const cards = (name: string) => [...part(name).querySelectorAll('[data-task]')].map((el) => el.getAttribute('data-task'));
const inMenu = () => [...document.querySelectorAll<HTMLElement>('[role^="menuitem"]')].map(wordsOf);

describe('the board on a phone', () => {
  it('is one page that begins with what waits for the person and ends with the backlog', async () => {
    await board(ALL);
    expect(heads()).toEqual(['Waiting2', 'In progress1', 'Done1', 'Backlog2']);
    expect([cards('Waiting').sort(), cards('In progress'), cards('Backlog')]).toEqual([['f', 'w'], ['p'], ['b1', 'b2']]);
    expect(document.querySelector('nav[aria-label="Columns"]')).toBeNull();
  });

  it('has only the parts in which there is a task', async () => {
    await board([{ id: 'b1' }]);
    expect(heads()).toEqual(['Backlog1']);
    useTaskStore().put(aTask({ id: 'b1', title: 'Task b1', status: 'waiting' }));
    await settle();
    expect(heads()).toEqual(['Waiting1']);
  });

  it('has what is done as one line, which opens in place', async () => {
    await board(ALL);
    expect(cards('Done')).toEqual([]);
    const line = control(/^Done/, part('Done'));
    expect(line.getAttribute('aria-expanded')).toBe('false');
    line.focus();
    await press(/^Done/, part('Done'));
    expect(cards('Done')).toEqual(['d1']);
    expect(document.activeElement, 'the line stays where it is').toBe(control(/^Done/, part('Done')));
    expect([...part('Done').querySelectorAll('.archived button')].map(wordsOf)).toEqual(['Archived', 'Trash', 'Archive all']);
    await press(/^Done/, part('Done'));
    expect(cards('Done')).toEqual([]);
  });

  it('has one line for a task that is not at work yet, and cards for the others', async () => {
    await board(ALL);
    await press(/^Done/, part('Done'));
    const lines = (name: string) => part(name).querySelectorAll('.task-card--row').length;
    expect([lines('Waiting'), lines('In progress'), lines('Backlog'), lines('Done')]).toEqual([0, 0, 2, 1]);
  });

  it('follows no choice of a layout, and offers none', async () => {
    useBoardStore().$dispose();
    localStorage.setItem('wallfacer-display:board', JSON.stringify({ layout: 'list', group: 'tag', order: 'newest', finished: 'none' }));
    await board(ALL.map((t) => ({ ...t, tags: ['ui'] })));
    expect(heads()).toEqual(['Waiting2', 'In progress1', 'Done1', 'Backlog2']);
    expect(cards('Backlog'), 'in the order in which they start').toEqual(['b1', 'b2']);
    await press('More actions');
    expect(inMenu()).toEqual(['Automation: on', 'Chat', 'Terminal']);
  });

  it('still leads to what is over when nothing is done, and when nothing is there at all', async () => {
    await board([]);
    expect(textsIn(document.querySelector('.board')!)).toBe('No tasks yet Archived Trash');
    await press('Trash');
    expect(useUiStore().showTrash).toBe(true);
  });

  it('has the button for a new task beside the bar at the foot alone, and the filter in the bar', async () => {
    await board([], withFoot(Page));
    expect([...bar().querySelectorAll('button, input')].map((e) => e.getAttribute('aria-label'))).toEqual(['Filter tasks', 'More actions']);
    expect([...document.querySelectorAll('button')].filter((b) => (b.getAttribute('aria-label') ?? wordsOf(b)).startsWith('New'))).toHaveLength(1);
    expect(besideBar()).toEqual(['New task']);
    await press('New task');
    expect(useUiStore().newTask).toBe(true);
  });

  it('opens the filter over the bar, and takes it away with its words', async () => {
    await board([{ id: 'a' }, { id: 'b' }]);
    expect(() => field('Filter tasks')).toThrow();
    await press('Filter tasks');
    expect(document.activeElement).toBe(field('Filter tasks'));
    await fill(field('Filter tasks'), 'Task b');
    expect(cards('Backlog')).toEqual(['b']);
    expect(heads()).toEqual(['Backlog1 of 2']);
    await fill(field('Filter tasks'), 'nowhere');
    expect(wordsOf(document.querySelector('main')!)).toContain('No tasks match “nowhere”.');
    expect(wordsOf(document.querySelector('main')!)).not.toContain('No tasks yet');
    await press('Close search');
    expect(cards('Backlog')).toEqual(['a', 'b']);
    expect(document.activeElement).toBe(control('Filter tasks'));
  });

  it('opens what a wide bar has as a panel from the menu', async () => {
    await board([]);
    await press('More actions');
    await press('Automation: on');
    expect([...document.querySelectorAll('[role=switch]')].map((s) => s.textContent!.trim())).toContain('Merge');
    await settle();
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await nextTick();
    expect(document.querySelector('[role=switch]')).toBeNull();
  });
});
