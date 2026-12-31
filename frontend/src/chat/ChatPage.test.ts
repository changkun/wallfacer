// The page of a chat that belongs to no project: which one an address shows, what is in the bar, and
// where what comes of it belongs.
import { beforeEach, describe, expect, it } from 'vitest';
import { aChat, message } from '../../tests/chat';
import { control, field, fill, press, settle, stores, textsIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { choose, openProject, part } from '../../tests/project';
import { aTask } from '../../tests/task';
import type { Task } from '../api/types';
import { routes } from '../router';
import { useProjectsStore } from '../projects/projects';
import { useChatStore } from './chats';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); windowIs(1440); });

const title = () => document.querySelector('h1')?.textContent;
const messages = () => part('Messages') && textsIn(part('Messages')!);
const listed = () => [...document.querySelectorAll('nav[aria-label="Chats"] [data-chat] .list-row__name')].map((el) => el.textContent);
const chats = () => [aChat('a', 'Rail'), aChat('b', 'Names'), aChat('p', 'Doubled rows', { project: 'p1' })];
const SAID: Record<string, string> = { a: 'About the rail', b: 'Which names?', p: 'Rows are doubled' };
const says = { 'GET /agent/messages': (_: unknown, url: URL) => { const said = SAID[url.searchParams.get('thread')!]; return said ? [message('user', said)] : []; } };
const open = <Call extends string = never>(at: string, answers?: Answers<Call>, tasks?: Task[]) => (
  openProject({ pinia, at, chats: chats(), tasks, answers: { ...says, ...answers } as Answers<Call> }));

describe('the address', () => {
  it('names the chat, which has the page for itself', async () => {
    await open('/chat?chat=b');
    expect([title(), messages()]).toEqual(['Names', 'Which names?']);
    expect([part('Work'), document.querySelector('.project-side')]).toEqual([null, null]);
  });

  it('without a name shows the one that was used last', async () => {
    await open('/chat');
    expect([title(), messages()]).toEqual(['Rail', 'About the rail']);
  });

  it('leads to the project of a chat that belongs to one', async () => {
    const { router } = await open('/chat?chat=p');
    expect([title(), messages(), router.currentRoute.value.fullPath]).toEqual(['Reports', 'Rows are doubled', '/projects/p1?chat=p']);
  });

  it('can be one that chats had before', () => {
    const [chat, named] = ['/chat', '/chat/:chat'].map((path) => routes.find((r) => r.path === path)!);
    const former = (query: Record<string, string>) => (chat.beforeEnter as (to: { query: object }) => unknown)({ query });
    expect([former({ thread: 'b' }), former({ view: 'all', chat: 'b' }), former({ view: 'chat' })]).toEqual([
      { path: '/chat', query: { chat: 'b' } }, { path: '/chat', query: { chat: 'b', view: 'history' } }, { path: '/chat', query: {} },
    ]);
    expect([former({ chat: 'b' }), former({ view: 'history' }), former({})]).toEqual([true, true, true]);
    expect((named.redirect as (to: object) => unknown)({ params: { chat: 'b' }, query: {} })).toEqual({ path: '/chat', query: { chat: 'b' } });
  });
});

describe('what is in the bar', () => {
  it('is the name of the chat, which can be changed, and what can be done with it', async () => {
    const { sent } = await open('/chat?chat=b', { 'PATCH /agent/sessions/b': aChat('b', 'Names of the parts'), 'POST /projects/p1/work': null });
    await choose('More for “Names”', 'Rename');
    await fill(field('Chat name'), 'Names of the parts');
    field('Chat name').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true, cancelable: true }));
    await settle();
    expect(title()).toBe('Names of the parts');
    await choose('More for “Names of the parts”', 'Move to Reports');
    expect(sent('POST /projects/p1/work')).toEqual([{ chats: ['b'] }]);
  });

  it('leads to the other chats of no project, and back', async () => {
    const { router } = await open('/chat?chat=b');
    await press('History');
    expect([title(), listed(), router.currentRoute.value.query.view]).toEqual(['Chats', ['Rail', 'Names'], 'history']);
    expect(document.querySelector('[aria-label^="More for “Names”"]')?.closest('header')).toBeNull();
    await press(/^Rail/, part('Chats')!);
    expect([title(), messages(), router.currentRoute.value.fullPath]).toEqual(['Rail', 'About the rail', '/chat?chat=a']);
  });

  it('is for a new chat only its name and the way to the others', async () => {
    await open('/chat?chat=new');
    expect([title(), document.querySelector('header [aria-label^="More for"]')]).toEqual(['New chat', null]);
    expect(control('History')).not.toBeNull();
  });

  it('has the way back to the projects on a phone', async () => {
    windowIs(390);
    await open('/chat?chat=b');
    expect(document.querySelector<HTMLAnchorElement>('header a[href="/projects"]')).not.toBeNull();
  });
});

describe('what comes of the chat', () => {
  it('belongs to no project', async () => {
    const server = await open('/chat?chat=new');
    expect([useProjectsStore().view, useProjectsStore().forNew]).toEqual(['', '']);
    await fill(field('Message'), 'Where do we begin?');
    await press('Send');
    expect(server.sent('POST /agent/sessions')).toEqual([{}]);
    expect(server.router.currentRoute.value.fullPath).toBe(`/chat?chat=${useChatStore().open}`);
    await server.router.push('/board');
    await settle();
    expect(useProjectsStore().view).toBe('*');
  });

  it('opens over the page, on which the chat stays', async () => {
    const { router } = await open('/chat?chat=b', {}, [aTask({ id: 't', title: 'Export', status: 'waiting' })]);
    await router.push('/board?task=t');
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/chat?chat=b&task=t');
    expect([messages(), wordsOf(document.querySelector('.open-task__top')!)]).toEqual(['Which names?', expect.stringContaining('Export')]);
  });

  it('is what was changed last, for a new chat to go on with', async () => {
    const { router } = await open('/chat?chat=new');
    await press(/^Names/, document.querySelector<HTMLElement>('[aria-labelledby="before-chat"]')!);
    expect(router.currentRoute.value.fullPath).toBe('/chat?chat=b');
  });
});
