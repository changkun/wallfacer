import { beforeEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import type { Task } from '../api/types';
import { atFoot, withFoot } from '../../tests/foot';
import { control, field, fill, openWorkspace, press, serve, settle, show, stores, windowIs, wordsOf } from '../../tests/page';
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
  openWorkspace('one', ['/repo'], { automation: { autoimplement: true, autotest: false, autosubmit: false, autosync: false, review: false, repair: false, revise: false } });
  useTaskStore().replace([{ id: 'a' }, { id: 'b' }, { id: 'c', status: 'waiting' }].map((t) => aTask({ title: t.id, ...t } as Partial<Task>)));
  windowIs(390);
});
const bar = () => document.querySelector('header')!;
const names = () => document.querySelector<HTMLElement>('nav[aria-label="Columns"]')!;
const inMenu = () => [...document.querySelectorAll<HTMLElement>('[role^="menuitem"]')].map(wordsOf);

describe('the board on a phone', () => {
  it('names all columns with their numbers over the one in view, and brings another into view', async () => {
    const brought = vi.spyOn(HTMLElement.prototype, 'scrollIntoView').mockImplementation(() => {});
    await show(Page, { pinia, at: '/board' });
    expect([...names().children].map((b) => b.textContent)).toEqual(['Backlog2', 'In progress0', 'Waiting1', 'Done0']);
    expect(names().compareDocumentPosition(document.querySelector('section[aria-label="Backlog"]')!)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    await press(/^Waiting/, names());
    expect((brought.mock.contexts[0] as HTMLElement).getAttribute('aria-label')).toBe('Waiting');
  });

  it('has the rows of a board as parts of the column in view', async () => {
    useBoardStore().change({ group: 'status', rows: 'tag' });
    useTaskStore().replace([{ id: 'a', tags: ['web'] }, { id: 'b', tags: ['cli'] }, { id: 'c', status: 'waiting', tags: ['web'] }].map((t) => aTask({ title: t.id, ...t } as Partial<Task>)));
    await show(Page, { pinia, at: '/board' });
    expect([...names().children].map((b) => b.textContent)).toEqual(['Backlog2', 'In progress0', 'Waiting1', 'Done0']);
    const parts = (column: string) => [...document.querySelectorAll(`section[aria-label="${column}"] section`)].map((s) => [s.getAttribute('aria-label'), s.querySelectorAll('.task-card').length]);
    expect(parts('Backlog')).toEqual([['cli', 1], ['web', 1]]);
    expect(parts('Waiting')).toEqual([['web', 1]]);
  });

  it('marks the name of the column to which a finger went', async () => {
    await show(Page, { pinia, at: '/board' });
    const columns = document.querySelector('section[aria-label="Backlog"]')!.parentElement!;
    vi.spyOn(columns, 'scrollWidth', 'get').mockReturnValue(1560);
    columns.scrollLeft = 780;
    columns.dispatchEvent(new Event('scroll'));
    await nextTick();
    expect(names().querySelector('[aria-current]')!.textContent).toBe('Waiting1');
  });

  const inBar = () => [...bar().querySelectorAll('button, input')].map((e) => e.getAttribute('aria-label'));

  it('has the button for a new task at the foot, the filter in the bar, and the rest in its menu', async () => {
    await show(withFoot(Page), { pinia, at: '/board' });
    expect(inBar()).toEqual(['Filter tasks', 'More actions']);
    await press('New task', atFoot()[0]);
    expect(useUiStore().newTask).toBe(true);
    await press('More actions');
    expect(inMenu()).toEqual(['Trash', 'Display', 'Automation: on', 'Terminal']);
    await press('Trash');
    expect(useUiStore().showTrash).toBe(true);
  });

  it('opens the filter over the bar, and takes it away with its words', async () => {
    await show(Page, { pinia, at: '/board' });
    expect(() => field('Filter tasks')).toThrow();
    await press('Filter tasks');
    expect(document.activeElement).toBe(field('Filter tasks'));
    await fill(field('Filter tasks'), 'b');
    expect(document.querySelectorAll('section[aria-label="Backlog"] .task-card')).toHaveLength(1);
    await press('Close search');
    expect(document.querySelectorAll('section[aria-label="Backlog"] .task-card')).toHaveLength(2);
    expect(document.activeElement).toBe(control('Filter tasks'));
  });

  it('opens what a wide bar has as a panel from the menu', async () => {
    await show(Page, { pinia, at: '/board' });
    await press('More actions');
    await press('Automation: on');
    expect(control('Merge finished work').getAttribute('role')).toBe('switch');
    await settle();
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await nextTick();
    await press('More actions');
    await press('Display');
    expect(control('Finished tasks')).toBeTruthy();
  });
});
