// The chats in the sidebar: a new one from every page, and those that belong to no project.
import { beforeEach, describe, expect, it } from 'vitest';
import { nextTick } from 'vue';
import { aChat, message } from '../../tests/chat';
import { control, field, fill, press, settle, stores, windowIs, wordsOf } from '../../tests/page';
import { openProject } from '../../tests/project';
import { aTask } from '../../tests/task';
import { useChatStore } from '../chat/chats';
import { useTaskStore } from '../stores/tasks';
import AppRail from './AppRail.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); windowIs(1440); });

const Rail = { components: { AppRail }, template: '<AppRail :collapsed="false" />' };
const Folded = { components: { AppRail }, template: '<AppRail :collapsed="true" />' };
const nav = () => document.querySelector<HTMLElement>('nav[aria-label="Pages"]')!;
const section = () => document.querySelector<HTMLElement>('[aria-labelledby="rail-chats"]');
const rows = () => [...section()?.querySelectorAll('.nav-label') ?? []].map((l) => l.textContent);
const marked = () => [...nav().querySelectorAll('[aria-current="page"]')].map((a) => a.querySelector('.nav-label')!.textContent);
const menuOf = () => [...document.querySelectorAll('[role="menuitem"]')].map((m) => wordsOf(m));
const ago = (minutes: number) => ({ updated: new Date(Date.now() - minutes * 60_000).toISOString() });
const says = (text: string) => ({ 'GET /agent/messages': [message('user', text)] });

describe('a new chat', () => {
  it('is begun from another page, is empty and has the cursor in its field', async () => {
    const { router, sent } = await openProject({ pinia, at: '/board', beside: Rail, chats: [aChat('a', 'Rail')], answers: says('About the rail') });
    await press('New chat', nav());
    expect(router.currentRoute.value.fullPath).toBe('/chat?chat=new');
    expect(document.body.textContent).toContain('What should we work on?');
    expect(document.activeElement).toBe(field('Message'));
    expect(sent('POST /agent/sessions')).toEqual([]);
  });

  it('belongs to no project where the page is about one, and is not made by a second press', async () => {
    const { router, sent } = await openProject({ pinia, at: '/projects/p1', beside: Rail, chats: [aChat('b', 'Doubled rows', { project: 'p1' })], answers: says('Rows are doubled') });
    await press('New chat', nav());
    (document.activeElement as HTMLElement).blur();
    await press('New chat', nav());
    expect([router.currentRoute.value.fullPath, document.activeElement]).toEqual(['/chat?chat=new', field('Message')]);
    expect(rows()).toEqual([]);
    await fill(field('Message'), 'Where do we begin?');
    await press('Send');
    expect(sent('POST /agent/sessions')).toEqual([{}]);
    expect(rows()).toHaveLength(1);
  });

  it('takes the place of the chat that is open', async () => {
    const { router } = await openProject({ pinia, at: '/chat?chat=a', beside: Rail, chats: [aChat('a', 'Rail')], answers: says('About the rail') });
    expect(marked()).toEqual(['Rail']);
    await press('New chat', nav());
    expect([router.currentRoute.value.query.chat, useChatStore().open, marked()]).toEqual(['new', 'new', ['New chat']]);
    expect(document.activeElement).toBe(field('Message'));
  });
});

describe('the chats of no project', () => {
  const chats = () => [
    aChat('old', 'Names', ago(50)), aChat('new', 'Rail', ago(5)), aChat('p', 'Doubled rows', { project: 'p1', ...ago(1) }),
    aChat('t', 'Task: Export', { mode: 'task', task_id: 'x', ...ago(2) }), aChat('z', 'Put away', { archived: true, ...ago(3) }),
  ];

  it('are listed with the newest first, without those of a project, of a task and of the archive', async () => {
    await openProject({ pinia, at: '/board', beside: Rail, chats: chats() });
    expect(rows()).toEqual(['Rail', 'Names']);
  });

  it('are not there while there are none, nor in the folded sidebar', async () => {
    await openProject({ pinia, at: '/board', beside: Rail, chats: chats().slice(2) });
    expect(section()).toBeNull();
    document.body.replaceChildren();
    await openProject({ pinia: stores(), at: '/chat?chat=new', beside: Folded, chats: chats() });
    expect(section()).toBeNull();
    expect(marked()).toEqual(['New chat']);
  });

  it('open on a page of their own, and no project is marked', async () => {
    const { router } = await openProject({ pinia, at: '/projects/p1', beside: Rail, chats: chats(), answers: says('Which names?') });
    expect(marked()).toEqual(['Reports']);
    await press('Names', section()!);
    expect([router.currentRoute.value.fullPath, marked()]).toEqual(['/chat?chat=old', ['Names']]);
    await router.push('/board');
    await settle();
    expect(marked()).toEqual(['Board']);
  });

  it('are eight at most, and the last row leads to all of them', async () => {
    const many = (n: number) => Array.from({ length: n }, (_, i) => aChat(`c${i}`, `Chat about ${i}`, ago(i)));
    const { router } = await openProject({ pinia, at: '/board', beside: Rail, chats: many(8) });
    expect(rows()).toHaveLength(8);
    useChatStore().list.data.value = { ...useChatStore().list.data.value!, chats: many(9) };
    await nextTick();
    expect(rows().slice(7)).toEqual(['Chat about 7', 'All chats']);
    await press('All chats', section()!);
    expect([router.currentRoute.value.fullPath, marked()]).toEqual(['/chat?view=history', ['All chats']]);
    expect(document.querySelectorAll('nav[aria-label="Chats"] [data-chat]')).toHaveLength(9);
    // One that has no row here is among all of them.
    await router.push('/chat?chat=c8');
    await settle();
    expect(marked()).toEqual(['All chats']);
    // On the page of the first project a chat of it is beside its work.
    await router.push('/projects/first?chat=c1');
    await settle();
    expect(marked()).toEqual(['General']);
  });

  it('say that the agent answers, that an answer was not seen, and that a task waits', async () => {
    const { state } = await openProject({ pinia, at: '/board', beside: Rail, chats: [aChat('a', 'Rail', ago(1)), aChat('b', 'Names', ago(2)), aChat('c', 'Export', ago(3)), aChat('d', 'Done', ago(4))] });
    useTaskStore().replace([aTask({ id: 'x', status: 'waiting', from_chat: { chat: 'c', proposal: '' } }), aTask({ id: 'y', status: 'done', from_chat: { chat: 'd', proposal: '' } })]);
    state.busy = 'a';
    await useChatStore().list.reload();
    useChatStore().talk('b').unread = true;
    await settle();
    expect([...section()!.querySelectorAll('a')].map((a) => a.getAttribute('aria-label'))).toEqual(['Rail, Answering', 'Names, Unread', 'Export, 1 task, 1 waiting', null]);
    expect(control('Rail, Answering', section()!).querySelector('.glyph')).not.toBeNull();
    expect(control(/^Export/, section()!).querySelector('.page-sign--waits')).not.toBeNull();
  });

  it('have the menu of the list of chats: another name, a project, the archive', async () => {
    const renamed = { ...aChat('old', 'Names of the parts', ago(50)) };
    const { sent } = await openProject({ pinia, at: '/board', beside: Rail, chats: chats(), answers: {
      'PATCH /agent/sessions/old': renamed, 'POST /projects/p1/work': null, 'PATCH /agent/sessions/new': { ...aChat('new', 'Rail', ago(5)), archived: true },
    } });
    control('Names', section()!).dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true }));
    await settle();
    expect(menuOf()).toEqual(['Rename', 'Archive', 'Move to Reports', 'Clear']);
    await press('Rename');
    await fill(field('Chat name'), 'Names of the parts');
    field('Chat name').dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await settle();
    expect(rows()).toEqual(['Rail', 'Names of the parts']);

    await press('More for “Rail”');
    await press('Move to Reports');
    expect(sent('POST /projects/p1/work')).toEqual([{ chats: ['new'] }]);
    await press('More for “Rail”');
    await press('Archive');
    expect(rows()).not.toContain('Rail');
  });
});
