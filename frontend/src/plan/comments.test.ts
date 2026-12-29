import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import type { OrganizationsHere } from '../api/types';
import type { CommentThread, SpecCommentPerson } from '../api/types.gen';
import { aThread, commentsOnFiles, said } from '../../tests/comments';
import { useChatWindowStore } from '../chat/chatWindow';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { anOrganization, joined } from '../../tests/organizations';
import { atFoot, fieldAtFoot } from '../../tests/foot';
import { theText } from '../../tests/files';
import { alerts, control, FakeStream, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, windowIs } from '../../tests/page';
import { aSpec, aTree } from '../../tests/specs';
import PlanPage from './PlanPage.vue';

vi.mock('../ui/diagram/diagrams', () => ({ enhanceMermaid: vi.fn(), watchThemeReinit: vi.fn() }));

const WS = '/home/ada/shop';
/** One on the sentence in the middle of the spec. */
const onCart = (id: string, state: CommentThread['state'] = 'open', over: Partial<CommentThread> = {}) => aThread(id, state, {
  path: 'specs/a.md', from: 7, to: 7, lines: 'The cart is emptied.', receiver: { kind: 'chat', id: '', name: '' }, ...over,
});
const teams = (id: string, over: Partial<CommentThread> = {}) => onCart(id, 'open', { shared: true, said: [said(`${id}-1`, 'Why is that?', { person: 'x-1' })], ...over });

let threads: CommentThread[];
let people: Record<string, SpecCommentPerson>;
let unreadable: string[];
/** With nothing joined, comments go over the server that Wallfacer was started with. */
let now: OrganizationsHere;
let server: ReturnType<typeof serve>;
beforeEach(() => {
  threads = [onCart('c1')];
  people = {};
  unreadable = [];
  now = joined([], { comments: 'connected' });
});

async function open(options: { auth?: boolean; me?: unknown; wide?: boolean; of?: string } = {}) {
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(options.wide === false ? 500 : 1000);
  const pinia = stores();
  server = serve({
    'GET /specs/tree': aTree({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' }), aSpec('specs/b.md', { title: 'Beta' })] }),
    'GET /specs/stale-candidates': { candidates: [] },
    'GET /explorer/task-prompts': [],
    'GET /explorer/file': theText('---\ntitle: x\n---\n\nIntro.\n\nThe cart is emptied.\nAt midnight.\n\nLast.\n'),
    'GET /api/me': options.me ?? null,
    'GET /api/organizations': () => now,
    'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: '' },
  }, commentsOnFiles(threads, () => ({ people, unreadable })));
  openWorkspace('one', [WS]);
  useOpenWorkspaceStore().state!.workspace.organization = options.of ?? '';
  useConfigStore().$patch({ server: { auth_enabled: options.auth ?? false } as never });
  if (options.me) useAuthStore().$patch({ me: options.me, loaded: true } as never);
  return show(PlanPage, { pinia, at: '/plan?spec=specs/a.md' });
}
const cards = () => [...document.querySelectorAll<HTMLElement>('article')];
const card = () => cards()[0];
const unfold = (within = card()) => press(/./, within);
const text = () => document.body.textContent!;
const changed = async () => { FakeStream.of('/comments/stream').send('comments', {}); await settle(); };
async function select(words: string) {
  const line = [...document.querySelectorAll('[data-source-line]')].find((el) => el.textContent!.includes(words))!;
  const range = document.createRange();
  range.selectNodeContents(line.firstChild!);
  vi.spyOn(window, 'getSelection').mockReturnValue({ rangeCount: 1, isCollapsed: false, getRangeAt: () => range, toString: () => words, removeAllRanges: () => {} } as never);
  document.dispatchEvent(new Event('selectionchange'));
  await vi.waitFor(() => control('Comment'));
}

describe('a comment', () => {
  it('begins on what is selected, and goes to the agent', async () => {
    threads.length = 0;
    await open();
    await select('The cart is emptied.');
    await press('Comment');
    const side = document.querySelector('.reading__side')!;
    await fill(field('Write a comment'), 'When?');
    await press('Comment', side);
    const begun = { folder: WS, path: 'specs/a.md', from: 7, to: 8, lines: 'The cart is emptied.\nAt midnight.', text: 'When?' };
    expect(server.sent('POST /comments')).toEqual([begun]);
    expect(card().textContent).toContain('Not sent');
    expect(side.querySelector('[role="textbox"]')).toBeNull();
    // Nobody has worked on this spec yet.
    threads[0].receiver = { kind: 'chat', id: '', name: '' };
    await changed();
    expect(side.textContent).toContain('a new chat');
    await press('Send 1 comment');
    expect(server.sent('POST /comments/send')).toEqual([{ threads: ['c1'], new: false }]);
    expect(card().textContent).toContain('Sent');
    expect(() => control(/^Send/)).toThrow();
  });
  it('goes to the chat about the spec, or to a new one', async () => {
    threads[0].receiver = { kind: 'chat', id: 's1', name: 'Alpha' };
    await open();
    await press('Send to');
    await press('a new chat');
    await press('Send 1 comment');
    expect(server.sent('POST /comments/send')).toEqual([{ threads: ['c1'], new: true }]);
  });
  it('that an agent has leads to its chat', async () => {
    threads = [onCart('c1', 'given', { receiver: { kind: 'chat', id: 's1', name: 'Alpha' } })];
    await open();
    await unfold();
    await press('Sent');
    expect(useChatWindowStore().open).toBe(true);
    expect(server.calls.map((c) => c.call)).toContain('PATCH /agent/sessions/s1');
  });
  it('opens at its card, shows its place, and is answered', async () => {
    threads = [onCart('c1', 'answered', { said: [said('a', 'How small?'), said('b', 'Ten entries.', { agent: true })] })];
    await open();
    expect(document.querySelector('mark')!.textContent).toBe('The cart is emptied.\nAt midnight.');
    document.querySelector<HTMLElement>('mark')!.click();
    await settle();
    expect(document.querySelector('mark')!.classList.contains('is-open')).toBe(true);
    expect(card().textContent).toContain('Ten entries.');
    await press('Reply', card());
    await fill(field('Reply', card()), 'Make it twenty.');
    await press('Reply', card());
    expect(server.sent('POST /comments/c1')).toEqual([{ text: 'Make it twenty.' }]);
    expect(card().textContent).toContain('Not sent');
    await press('Collapse');
    expect(card().textContent).not.toContain('Ten entries.');
  });
  it('keeps an answer that was not sent, and says why', async () => {
    threads = [onCart('c1', 'answered')];
    await open();
    server.answers({ 'POST /comments/c1': new Refusal(502, 'The server did not take the comment.') });
    await unfold();
    await press('Reply', card());
    await fill(field('Reply', card()), 'My answer');
    await press('Reply', card());
    expect(alerts()[0]).toBe('The comment was not saved. The server did not take the comment.');
    expect(textIn(field('Reply', card()))).toBe('My answer');
  });
  it('has no button over a text without one', async () => {
    threads.length = 0;
    await open();
    expect(() => control(/^Comments/)).toThrow();
  });
  it('is resolved, and comes back when resolved ones are shown', async () => {
    threads = [onCart('c1', 'answered')];
    await open();
    await unfold();
    await press('Resolve');
    expect(card()).toBeUndefined();
    await press('Comments');
    await press('Resolved');
    expect(card().textContent).toContain('Resolved');
  });
  it('that lost its lines is below the text, also when its spec is gone', async () => {
    threads = [onCart('c1', 'answered', { from: 0, to: 0, lines: 'the old words' }), onCart('c2', 'open', { path: 'specs/gone.md', from: 0, to: 0 }), onCart('c3', 'open', { path: 'specs/b.md', from: 0, to: 0 })];
    await open();
    const lost = document.querySelector('[aria-label="Comments on removed lines"]')!;
    expect(lost.textContent).toContain('the old words');
    expect(lost.textContent).toContain('specs/gone.md');
    expect(lost.querySelectorAll('article')).toHaveLength(2);
    await press('Resolve', lost);
    expect(lost.querySelectorAll('article')).toHaveLength(1);
  });
  it('is asked for again when the text has changed, for its lines are elsewhere', async () => {
    await open();
    const asked = () => server.calls.filter((c) => c.call === 'GET /comments').length;
    const before = asked();
    server.answers({ 'GET /explorer/file': theText('Intro.\n\nMore.\n') });
    FakeStream.of('/explorer/file/stream').send('changed', {});
    await vi.waitFor(() => expect(asked()).toBe(before + 1));
  });
});

describe('the comments of a team', () => {
  it('have the names of the server, and tell the others apart', async () => {
    threads = [teams('c1', { said: [said('a', 'one', { person: 'p-2' }), said('b', 'two'), said('c', 'three', { person: 'p-9', at: '2026-12-03T00:00:00Z' }), said('d', 'four', { person: 'p-8', at: '2026-12-04T00:00:00Z' }), said('e', 'five', { person: 'p-2', agent: true })] })];
    people = { 'p-2': { name: 'Bo Li' } };
    await open();
    expect(card().textContent).toContain('Bo Li');
    await unfold();
    expect([...card().querySelectorAll('.comment__who')].map((who) => who.textContent)).toEqual(['Bo Li', 'You', 'Person 1', 'Person 2', 'Bo Li’s agent']);
    expect(text()).not.toContain('p-9');
  });
  it('cannot be changed, and what others say goes to an agent one by one', async () => {
    threads = [teams('c1'), teams('c2', { from: 10, to: 10, said: [said('a', 'Mine')] })];
    await open();
    control('Send 1 comment');
    await unfold();
    expect(() => control('Edit comment', card())).toThrow();
    await press('Send to agent', card());
    expect(server.sent('POST /comments/send')).toEqual([{ threads: ['c1'], new: false }]);
    control('Send 1 comment');
    await unfold(cards()[1]);
    expect(() => control('Send to agent')).toThrow();
  });
  it('are apart from those that are only here', async () => {
    threads = [teams('c1'), onCart('c2', 'open', { from: 10, to: 10 })];
    await open();
    await unfold();
    expect(card().textContent).not.toContain('Only on this computer');
    await unfold(cards()[1]);
    expect(cards()[1].textContent).toContain('Only on this computer');
  });
  it('are for somebody who is signed in, where people sign in', async () => {
    await open({ auth: true });
    useAuthStore().$patch({ me: null, loaded: true } as never);
    await settle();
    expect(text()).toContain('Sign in to share comments with your team.');
    expect(card().textContent).toContain('Words of c1');
  });
  it('need no sign-in on a computer that is connected to a server', async () => {
    now = joined();
    await open({ auth: true, me: null, of: anOrganization().id });
    expect(text()).not.toContain('Sign in');
  });
  it('are shared once the person says so, who is told with whom', async () => {
    now = joined([], { on: false, comments: 'off' });
    await open();
    server.answers({ 'PUT /api/organizations': () => (now = joined([], { comments: 'connected' })) });
    expect(text()).toContain('Comments are private. Share those on specs with your organization?');
    await press('Share comments');
    expect(server.sent('PUT /api/organizations')).toEqual([{ on: true }]);
    expect(text()).not.toContain('Comments are private');
  });
  it('do not go to the organization while the connection to it is off', async () => {
    now = joined([anOrganization({ state: 'off' })], { on: false });
    await open({ of: anOrganization().id });
    server.answers({ 'PUT /api/organizations': () => (now = joined()) });
    expect(text()).toContain('Comments are private while Acme is disconnected.');
    await press('Connect');
    expect(text()).not.toContain('Comments are private');
  });
  it('are nobody else’s in a workspace that belongs to none', async () => {
    now = joined();
    await open();
    await unfold();
    expect(text()).not.toMatch(/share|only you|only on this/i);
  });
  it('are no matter without a server', async () => {
    now = joined([]);
    await open();
    expect(text()).not.toMatch(/share|only on this/i);
    await unfold();
    expect(card().textContent).not.toContain('Only on this computer');
  });
  it('say why those on a repository are not here', async () => {
    unreadable = ['github.com/acme/shop'];
    await open();
    expect(text()).toContain('Comments on github.com/acme/shop could not be loaded: no read access to the repository.');
    unreadable = [];
    await changed();
    expect(text()).not.toContain('no read access');
  });
  it.each([
    ['refused', '', 'the comment server rejected your sign-in'], ['connecting', '', 'Connecting to the comment server…'],
    ['refused', anOrganization().id, 'this computer was removed'], ['signed-out', anOrganization().id, 'Join the organization again'],
  ] as const)('do not come while the connection is %s', async (state, of, words) => {
    now = of ? joined([anOrganization({ state })]) : joined([], { comments: state });
    await open({ of });
    expect(text()).toContain(words);
  });
  it('come as soon as the computer is connected', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    onTestFinished(() => { vi.useRealTimers(); });
    const connected = now;
    now = joined([], { comments: 'connecting' });
    await open();
    expect(text()).toContain('Connecting');
    now = connected;
    vi.advanceTimersByTime(5000);
    await vi.waitFor(() => expect(text()).not.toContain('Connecting'));
  });
});

it('says why the comments cannot be loaded, and asks again', async () => {
  threads = [];
  await open();
  server.answers({ 'GET /comments': new Refusal(500, 'The comments cannot be read.') });
  await changed();
  expect(text()).toContain('The comments could not be loaded. The comments cannot be read.');
  server.answers({ 'GET /comments': { threads: [] } });
  await press('Try again');
  expect(text()).not.toContain('could not be loaded');
});

it('without room beside the text, the comments are in a dialog', async () => {
  await open({ wide: false });
  expect(card()).toBeUndefined();
  await press('Comments 1');
  const dialog = document.querySelector('[role="dialog"]')!;
  expect(dialog.textContent).toContain('Words of c1');
  await press('Send 1 comment', dialog);
  expect(server.sent('POST /comments/send')).toHaveLength(1);
});

it('on a phone, one is answered at the foot of that dialog', async () => {
  windowIs(390);
  threads = [onCart('c1', 'answered', { said: [said('a', 'How small?'), said('b', 'Ten entries.', { agent: true })] })];
  await open({ wide: false });
  await press(/^Comments/);
  await unfold();
  await press('Reply');
  expect(document.querySelector('[role="dialog"]')!.contains(fieldAtFoot())).toBe(true);
  await fill(fieldAtFoot()!, 'Make it twenty.');
  await press('Reply', atFoot()[0]);
  expect(server.sent('POST /comments/c1')).toEqual([{ text: 'Make it twenty.' }]);
  expect(fieldAtFoot()).toBeNull();
});
