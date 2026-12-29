// A note that a team shares: who can do what with it, and when its page is read again.
import { beforeEach, describe, expect, it } from 'vitest';
import type { SharedBoardView } from '../api/types';
import { aView } from '../../tests/board';
import { aNote, anEntry, NotesWithQuestions } from '../../tests/notes';
import { field, fill, press, Refusal, serve, settle, show, stores, textIn, wordsOf, type Answers } from '../../tests/page';
import { useTeamStore } from '../team/team';
import { useToastStore } from '../ui/toast';
import type { Note } from './server';

const HERE = '/notes/2026-12-21-planning';
const mine = { board: 'app', id: 'n1', version: 1, sum: 's' };
const bos = { ...mine, from: 'bo' };
let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

const says = () => wordsOf(document.body);
const saved = () => document.querySelector('[role="status"].note__saved')!.textContent;
const side = () => { const at = document.querySelector<HTMLElement>('section[aria-label="Shared"]'); return at ? wordsOf(at) : null; };
const toasts = () => useToastStore().toasts.map((t) => t.message);
const news = (more: Partial<Omit<SharedBoardView, 'board'>> = {}) => useTeamStore().tell({ state: 'here', view: aView([], { ...more, board: { owner: 'chen' } }) });

/** What the menu of the note has, which is open afterwards. */
async function choices(): Promise<string[]> {
  await press('More for this note');
  return [...document.querySelectorAll<HTMLElement>('[role="menuitem"]')].map(wordsOf);
}

/** A server with one note, and the board of a team in the workspace. */
async function open<Call extends string>(over: Partial<Note> = {}, answers?: Answers<Call>, board: 'team' | 'none' | Partial<SharedBoardView['board']> = 'team') {
  const has = { now: aNote(over) };
  const server = serve({
    [`GET ${HERE}`]: () => has.now,
    [`POST ${HERE}/share`]: () => (has.now = { ...has.now, shared: mine, sent: true }),
    [`DELETE ${HERE}/share`]: () => { has.now = { ...has.now, shared: undefined, sent: undefined }; },
    [`DELETE ${HERE}`]: null,
    'GET /notes': { notes: [] },
  }, answers);
  if (board !== 'none') useTeamStore().tell({ state: 'here', view: aView([], { board: { owner: 'chen', ...(board === 'team' ? {} : board) } }) });
  const { router } = await show(NotesWithQuestions, { pinia, at: HERE });
  await settle();
  return { server, router, has };
}

it('is shared when its author says so, and not without a team', async () => {
  const { server } = await open({ transcript: true });
  expect(side()).toBeNull();
  expect(saved()).toBe('Saved');
  expect(await choices()).toEqual(['Share with the team Without its recording and transcript', 'Delete note']);
  await press(/^Share with the team/);
  expect(server.sent(`POST ${HERE}/share`)).toHaveLength(1);
  expect(side()).toBe('SharedYou shared it with App');
  expect(saved()).toBe('Saved for all');
  expect(toasts()).toEqual(['The note is shared with the team.']);
  expect(await choices()).toEqual(['Stop sharing', 'Delete note']);
});

it('has no word about sharing in a workspace of one person', async () => {
  await open({}, {}, 'none');
  expect(await choices()).toEqual(['Delete note']);
});

it('saves what was typed before it is shared', async () => {
  const typed: string[] = [];
  const { server } = await open({}, { [`PUT ${HERE}`]: (body: { title: string; text: string }) => { typed.push(body.title); return aNote({ ...body, version: 'v2' }); } });
  await fill(field('Title'), 'Planning again');
  await choices();
  await press(/^Share with the team/);
  expect(typed).toEqual(['Planning again']);
  const calls = server.calls.map((c) => c.call);
  expect(calls.indexOf(`PUT ${HERE}`)).toBeLessThan(calls.indexOf(`POST ${HERE}/share`));
});

it('says why it is not shared', async () => {
  await open({}, { [`POST ${HERE}/share`]: new Refusal(503, 'The server of your team does not answer.', 'team_server_unavailable') });
  await choices();
  await press(/^Share with the team/);
  expect(toasts()).toEqual([expect.stringContaining('The server of your team does not answer.')]);
  expect(side()).toBeNull();
});

it('can be taken back by its author, who keeps it', async () => {
  const { server, router } = await open({ shared: mine, sent: true });
  await choices();
  await press('Stop sharing');
  expect(server.sent(`DELETE ${HERE}/share`)).toHaveLength(1);
  expect(side()).toBeNull();
  expect(router.currentRoute.value.path).toBe(HERE);
});

it('says before it is deleted that the team loses it, too', async () => {
  const { server, router } = await open({ shared: mine, sent: true });
  await choices();
  await press('Delete note');
  expect(says()).toContain('and the team loses it, too');
  await press('Delete the note');
  expect(server.sent(`DELETE ${HERE}`)).toHaveLength(1);
  expect(router.currentRoute.value.path).toBe('/notes');
});

describe('one of somebody else', () => {
  it('can be written in, and the rest is up to them', async () => {
    await open({ shared: bos, sent: true });
    expect(side()).toBe('SharedBo shared it with App');
    expect(textIn(field('Text'))).toBe('Ship it.');
    const names = [...document.querySelectorAll('main button, main [role="tab"]')].map((b) => b.getAttribute('aria-label') ?? b.textContent!.trim());
    for (const name of ['Write up', 'Record', 'Transcript', 'More for this note']) expect(names).not.toContain(name);
  });

  it('can be taken off the board by the lead of its project', async () => {
    const reports = { id: 'p1', name: 'Reports', goal: '', lead: 'ada', specs: [], version: 1 };
    await open({ shared: bos, sent: true, project: 'p1' });
    news({ projects: [{ ...reports, lead: 'bo' }] });
    await settle();
    expect(document.querySelector('[aria-label="More for this note"]')).toBeNull();
    news({ projects: [reports] });
    await settle();
    expect(await choices()).toEqual(['Stop sharing']);
  });

  it('can be taken off the board by the owner of the board, and is gone then', async () => {
    const { server, router } = await open({ shared: bos, sent: true }, {}, { owner: 'ada' });
    expect(await choices()).toEqual(['Stop sharing']);
    await press('Stop sharing');
    expect(server.sent(`DELETE ${HERE}/share`)).toHaveLength(1);
    expect(router.currentRoute.value.path).toBe('/notes');
  });

  it('stays when it is the person’s own, from another computer', async () => {
    const { router } = await open({ shared: { ...mine, from: 'ada' }, sent: true });
    expect(side()).toBe('SharedYou shared it with App');
    expect(await choices()).toEqual(['Stop sharing']);
    await press('Stop sharing');
    expect(router.currentRoute.value.path).toBe(HERE);
  });
});

it('is read again when somebody has written in it, and says whether the others have the text', async () => {
  const { has } = await open({ shared: mine });
  expect(saved()).toBe('Saved here');
  has.now = { ...has.now, sent: true };
  news({ notes_at: 2, revision: 2 });
  await settle();
  expect(saved()).toBe('Saved for all');
  has.now = { ...has.now, text: 'Ship it on Monday.', version: 'v2' };
  news({ notes_at: 3, revision: 3 });
  await settle();
  expect(textIn(field('Text'))).toBe('Ship it on Monday.');
});

it('says where the text is that was written at the same time', async () => {
  const { router } = await open({ shared: { ...bos, kept: 'my-version' }, sent: true }, { 'GET /notes/my-version': aNote({ id: 'my-version', title: 'Planning (my version)' }) });
  expect(side()).toContain('Somebody else changed it at the same time as you.');
  await press('a note of its own');
  expect(router.currentRoute.value.path).toBe('/notes/my-version');
});

it('is named in the list with who has shared it, and the list is read again', async () => {
  const list = { notes: [anEntry({ shared: bos, people: ['Dora'] }), anEntry({ id: 'b', name: 'Budget', shared: mine }), anEntry({ id: 'c', name: 'Private' })] };
  serve({ 'GET /notes': () => list });
  news();
  await show(NotesWithQuestions, { pinia, at: '/notes' });
  await settle();
  const rows = () => [...document.querySelectorAll<HTMLElement>('.note-row__about')].map(wordsOf);
  expect(rows()).toEqual(['Shared by Bo · Dora · Ship it.', 'Shared · Ship it.', 'Ship it.']);
  list.notes = list.notes.slice(2);
  news({ notes_at: 2, revision: 2 });
  await settle();
  expect(rows()).toEqual(['Ship it.']);
});
