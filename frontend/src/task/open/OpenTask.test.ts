// An open task over the page that it was opened on, as a panel beside it and over all of it: how a
// person comes back, with the bar of the console over both. The history is that of the browser, since
// the way back depends on it.
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { defineComponent, h } from 'vue';
import { setActivePinia } from 'pinia';
import { createWebHistory, RouterView, type RouterHistory } from 'vue-router';
import { control, field, fill, key, openWorkspace, press, serve, settle, show, stores, textIn, windowIs, wordsOf } from '../../../tests/page';
import { withProjects } from '../../../tests/projects';
import { aTask, historyOf } from '../../../tests/task';
import BoardPage from '../../board/BoardPage.vue';
import { useTaskStore } from '../../stores/tasks';
import ConfirmDialog from '../../ui/ConfirmDialog.vue';
import PageBar from '../../ui/PageBar.vue';

const Console = defineComponent(() => () => [h(PageBar, { name: 'Board' }), h(RouterView), h(ConfirmDialog)]);
const routes = [{ path: '/board', component: BoardPage }, { path: '/:rest(.*)*', component: { template: '<main>Elsewhere</main>' } }];

let pinia: ReturnType<typeof stores>;
let history: RouterHistory;
beforeEach(() => {
  window.history.replaceState(null, '', '/');
  pinia = stores();
  serve({
    'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/evidence': { requirements: [] }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/comments': { threads: [] },
    'GET /tasks/{id}/pr': { repositories: [], offered: false }, 'GET /tasks/{id}/shipping': { ways: [] }, 'GET /tasks/{id}/events': historyOf([]),
  });
  useTaskStore().replace(['a', 'b'].map((id) => aTask({ id, title: `Task ${id}`, status: 'waiting', turns: 1, session_id: 's' })));
});
afterEach(() => history.destroy());

/** Goes through these addresses one after the other, in one tab. */
async function visit(...at: string[]) {
  history = createWebHistory();
  const { router } = await show(Console, { pinia, at: at[0], routes, history });
  for (const next of at.slice(1)) {
    await router.push(next);
    await settle();
  }
  return router;
}
const open = () => document.querySelector('.open-task')?.getAttribute('aria-label') ?? '';
const board = () => document.querySelector<HTMLElement>('.board-host')!;
const address = () => `${location.pathname}${location.search}`;
const inBar = () => [...document.querySelectorAll('.topbar button')].map((b) => b.getAttribute('aria-label') ?? wordsOf(b)).join();
const back = () => document.querySelector<HTMLElement>('.topbar__over')!;
/** Going back in a history takes a moment, in a browser as here. */
const comes = (to: string) => expect.poll(address).toBe(to).then(settle);

describe('the panel of an open task', () => {
  beforeEach(() => windowIs(1400));
  const panel = () => document.querySelector<HTMLElement>('.open-task')!;
  const marked = () => [...document.querySelectorAll('.board-host [aria-current="true"]')].map(wordsOf);

  it('stands beside the board, which is used as before and has the card of the task marked', async () => {
    await visit('/board');
    expect(marked()).toEqual([]);
    await press('Task a');
    expect([open(), board().matches('[inert], .is-below'), marked()]).toEqual(['Task a', false, ['Task a']]);
    expect(inBar()).toContain('Automation');
    expect(document.querySelector('.topbar__over')).toBeNull();
    // What can be done with the task is in the head of its panel.
    expect([control('More actions', panel()).closest('.topbar'), control('Close', panel()) !== null]).toEqual([null, true]);
    await press('Task b');
    expect([open(), marked()]).toEqual(['Task b', ['Task b']]);
  });

  it('closes, and the page beside it stays with what its address names', async () => {
    const router = await visit('/board?project=web');
    await router.push('/board?project=web&task=a');
    await settle();
    const steps = window.history.length;
    await press('Close', panel());
    await comes('/board?project=web');
    expect([open(), window.history.length]).toEqual(['', steps]);
    // Opened by a link from another page, it leaves the board.
    await router.push('/shipping');
    await router.push('/board?task=a');
    await settle();
    await press('Close', panel());
    await comes('/board');
  });

  it('has the way back in its head where the person came from another page', async () => {
    await visit('/shipping', '/board?task=a');
    expect([wordsOf(back()), back().closest('.open-task') === panel(), back().getAttribute('href')]).toEqual(['Shipping', true, '/shipping']);
    back().click();
    await comes('/shipping');
  });

  it('gives way to all of the page and comes back, and the next task is a panel again', async () => {
    await visit('/board');
    await press('Task a');
    await press('Full width');
    expect([board().matches('[inert].is-below'), wordsOf(back()), back().closest('.topbar') !== null]).toEqual([true, 'Board', true]);
    expect([...document.querySelectorAll('h1')].map(wordsOf)).toEqual(['Task a']);
    await press('Side panel');
    expect([open(), board().matches('[inert]')]).toEqual(['Task a', false]);
    await press('Full width');
    back().click();
    await comes('/board');
    await press('Task b');
    expect([open(), board().matches('[inert]')]).toEqual(['Task b', false]);
  });

  it('still has all of the page after a reload', async () => {
    await visit('/board', '/board?task=a');
    await press('Full width');
    history.destroy();
    document.body.replaceChildren();
    setActivePinia(pinia = stores());
    useTaskStore().replace([aTask({ id: 'a', title: 'Task a', status: 'waiting' })]);
    await visit(address());
    expect([open(), board().matches('[inert]')]).toEqual(['Task a', true]);
  });

  it('is as wide as the person has pulled it', async () => {
    await visit('/board', '/board?task=a');
    const edge = document.querySelector<HTMLElement>('[role="separator"][aria-label="Task width"]')!;
    const before = Number(edge.getAttribute('aria-valuenow'));
    await key(edge, 'ArrowLeft');
    expect([Number(edge.getAttribute('aria-valuenow')), Number(localStorage.getItem('wallfacer-task-width'))]).toEqual([before + 20, before + 20]);
  });

  it('is left with Escape, but not by who writes beside it', async () => {
    await visit('/board', '/board?task=a');
    const elsewhere = document.body.appendChild(document.createElement('input'));
    elsewhere.focus();
    await key(elsewhere, 'Escape');
    expect(open()).toBe('Task a');
    elsewhere.remove();
    await key(document.body, 'Escape');
    await comes('/board');
  });
});

describe('the way back from an open task that has all of the page', () => {
  beforeEach(() => windowIs(1000)); // no room for two panes

  it('leads to the board as it was left, which stays below and has nothing in the bar', async () => {
    const router = await visit('/board');
    const card = document.querySelector<HTMLElement>('[data-task="a"]')!;
    const steps = window.history.length;
    expect(inBar()).toContain('Automation');
    await press('Task a');
    expect([open(), wordsOf(back()), board().matches('[inert]')]).toEqual(['Task a', 'Board', true]);
    expect(inBar()).not.toContain('Automation');
    expect([...document.querySelectorAll('h1')].map(wordsOf)).toEqual(['Task a']);
    back().click();
    await comes('/board');
    expect([open(), board().matches('[inert]')]).toEqual(['', false]);
    expect(document.querySelector('[data-task="a"]')).toBe(card);
    // It went back, so that Back of the browser does not open the task again.
    expect(window.history.length).toBe(steps + 1);
    expect(router.options.history.state.forward).toBe('/board?task=a');
  });

  it('leads to the page on which the task was opened, and so does Escape', async () => {
    await visit('/shipping', '/board?task=a');
    expect([wordsOf(back()), back().getAttribute('href')]).toEqual(['Shipping', '/shipping']);
    await key(document.body, 'Escape');
    await comes('/shipping');
    expect(document.body.textContent).toContain('Elsewhere');
  });

  it('names the project whose page the person came from, and the Inbox', async () => {
    await withProjects();
    await visit('/projects/p1?chat=c', '/board?task=a');
    expect([wordsOf(back()), back().getAttribute('href')]).toEqual(['Reports', '/projects/p1?chat=c']);
    await key(document.body, 'Escape');
    await comes('/projects/p1?chat=c');
    history.destroy();
    document.body.replaceChildren();
    await visit('/projects/first', '/board?task=a');
    expect(wordsOf(back())).toBe('General');
    history.destroy();
    document.body.replaceChildren();
    await visit('/inbox', '/board?task=b');
    expect([wordsOf(back()), back().getAttribute('href')]).toEqual(['Inbox', '/inbox']);
  });

  it('stays the same from one task to the next, and the browser goes back one by one', async () => {
    const router = await visit('/schedule', '/board?task=a', '/board?task=b');
    expect([open(), wordsOf(back())]).toEqual(['Task b', 'Schedule']);
    router.back();
    await comes('/board?task=a');
    expect([open(), wordsOf(back())]).toEqual(['Task a', 'Schedule']);
    await router.push('/board?task=b');
    await settle();
    await key(document.body, 'Escape');
    await comes('/schedule');
  });

  it('leads to the board where nothing is known of before, with what else the address names', async () => {
    await visit('/board?task=a&tab=activity&project=web');
    expect([open(), wordsOf(back())]).toEqual(['Task a', 'Board']);
    await key(document.body, 'Escape');
    await comes('/board?project=web');
  });

  it('is there again after the page was loaded anew', async () => {
    await visit('/shipping', '/board?task=a');
    history.destroy();
    document.body.replaceChildren();
    await visit(address());
    expect([open(), wordsOf(back())]).toEqual(['Task a', 'Shipping']);
  });

  it('is taken when the task is deleted while it is open', async () => {
    await visit('/shipping', '/board?task=a');
    useTaskStore().remove('a');
    await comes('/shipping');
    expect(document.querySelector('[role="alertdialog"]')).toBeNull();
  });

  it('leads to the board of another workspace that is opened meanwhile, and not to a page of the last one', async () => {
    await visit('/shipping', '/board?task=a');
    openWorkspace('two');
    await comes('/board');
    expect(open()).toBe('');
  });
});

describe.each([['as a panel', 1400], ['over all of the page', 1000]])('the keys of an open task %s', (_, width) => {
  beforeEach(() => windowIs(width));

  it('have the focus on the page, and give it back to the card', async () => {
    await visit('/board');
    control('Task b').focus();
    await press('Task b');
    expect(document.activeElement).toBe(document.querySelector('.open-task > .open-task__page'));
    await key(document.activeElement!, 'Escape');
    await comes('/board');
    expect(document.activeElement).toBe(control('Task b'));
  });

  it('leave a field first, whose text is kept', async () => {
    await visit('/board', '/board?task=a');
    const message = () => field('Message to the agent');
    await fill(message(), 'Shorter, please');
    message().focus();
    await key(message(), 'Escape');
    expect([open(), document.activeElement === document.querySelector('.open-task > .open-task__page')]).toEqual(['Task a', true]);
    await key(document.activeElement!, 'Escape');
    await comes('/board');
    await press('Task a');
    expect(textIn(message())).toBe('Shorter, please');
  });

  it('close what is open over the page, and not the page', async () => {
    await visit('/board', '/board?task=a');
    [...document.querySelectorAll<HTMLElement>('[aria-label="More actions"]')].at(-1)!.click();
    await settle();
    await key(document.activeElement!, 'Escape');
    expect([document.querySelector('[role="menu"]'), open()]).toEqual([null, 'Task a']);
  });
});
