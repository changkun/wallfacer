import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import type { OrganizationsHere } from '../api/types';
import type { CommentThread, SpecCommentPerson, SpecHeader } from '../api/types.gen';
import { aThread, commentsOnFiles, forLater, said } from '../../tests/comments';
import { useChatWindowStore } from '../chat/chatWindow';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { anOrganization, joined } from '../../tests/organizations';
import { atFoot, fieldAtFoot, withFoot } from '../../tests/foot';
import { theText } from '../../tests/files';
import { alerts, control, FakeStream, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, textsIn, windowIs, wordsOf } from '../../tests/page';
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

async function open(options: { auth?: boolean; me?: unknown; wide?: boolean; of?: string; spec?: Partial<SpecHeader>; phone?: boolean } = {}) {
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(options.wide === false ? 500 : 1000);
  const pinia = stores();
  server = serve({
    'GET /specs/tree': aTree({ [WS]: [aSpec('specs/a.md', { title: 'Alpha', ...options.spec }, { dispatchable: true }), aSpec('specs/b.md', { title: 'Beta' })] }),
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
  return show(options.phone ? withFoot(PlanPage) : PlanPage, { pinia, at: '/plan?spec=specs/a.md' });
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
  vi.spyOn(window, 'getSelection').mockReturnValue({ anchorNode: line.firstChild, rangeCount: 1, isCollapsed: false, getRangeAt: () => range, toString: () => words, removeAllRanges: () => {} } as never);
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
    await forLater();
    await press('Comment', side);
    const begun = { folder: WS, path: 'specs/a.md', from: 7, to: 8, lines: 'The cart is emptied.\nAt midnight.', text: 'When?' };
    expect(server.sent('POST /comments')).toEqual([begun]);
    expect(card().textContent).toContain('Not sent');
    expect(side.querySelector('[role="textbox"]')).toBeNull();
    // Nobody has worked on this spec yet.
    threads[0].receiver = { kind: 'chat', id: '', name: '' };
    await changed();
    expect(() => control('Send to'), 'there is no choice').toThrow();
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
    expect(document.querySelector<HTMLElement>('mark')!.dataset.open).toBe('');
    expect(card().textContent).toContain('Ten entries.');
    await press('Reply', card());
    await fill(field('Reply', card()), 'Make it twenty.');
    await forLater();
    await press('Reply', card());
    expect(server.sent('POST /comments/c1')).toEqual([{ text: 'Make it twenty.' }]);
    expect(card().textContent).toContain('Not sent');
    await press('Collapse');
    expect(card().textContent).not.toContain('Ten entries.');
  });
  it('goes to the agent at once with its answer', async () => {
    threads = [onCart('c1', 'answered')];
    await open();
    await unfold();
    await press('Reply', card());
    await fill(field('Reply', card()), 'Make it twenty.');
    await press('Send', card());
    expect(server.sent('POST /comments/send')).toEqual([{ threads: ['c1'], new: false }]);
  });
  it('goes to the agent with the words of others only when that is ticked', async () => {
    threads = [onCart('c1', 'answered', { said: [said('a', 'How small?', { person: 'kim' })] })];
    await open();
    await unfold();
    await press('Reply', card());
    expect((field('Send to agent') as HTMLInputElement).checked).toBe(false);
  });
  it('keeps an answer that was not sent, and says why', async () => {
    threads = [onCart('c1', 'answered')];
    await open();
    server.answers({ 'POST /comments/c1': new Refusal(502, 'The server did not take the comment.') });
    await unfold();
    await press('Reply', card());
    await fill(field('Reply', card()), 'My answer');
    await press('Send', card());
    expect(alerts()[0]).toBe('The comment was not saved. The server did not take the comment.');
    expect(textIn(field('Reply', card()))).toBe('My answer');
  });
  it('is counted once: as one that is not sent', async () => {
    threads = [onCart('c1'), onCart('c2'), onCart('c3', 'given'), onCart('c4', 'open', { from: 0, to: 0 })];
    await open();
    expect(textsIn(document.querySelector('.reading__top')!)).toBe('Comments Send 3');
  });
  it('marks the lines that it is about while it is written', async () => {
    threads.length = 0;
    await open();
    await select('The cart is emptied.');
    await press('Comment');
    expect(document.querySelector('mark')!.textContent).toBe('The cart is emptied.\nAt midnight.');
    await press('Cancel');
    expect(document.querySelector('mark')).toBeNull();
  });
  it('is resolved, and comes back when resolved ones are shown', async () => {
    threads = [onCart('c1', 'answered')];
    await open();
    expect(() => control('Resolved'), 'there are none').toThrow();
    await unfold();
    await press('Resolve');
    expect(card()).toBeUndefined();
    await press('1 resolved');
    expect(card().textContent).toContain('Resolved');
    await press('Resolved');
    expect(card()).toBeUndefined();
  });
  it('those that are resolved come back beside the text each time the column was closed', async () => {
    threads = [onCart('c1', 'resolved')];
    await open();
    for (let i = 0; i < 2; i += 1) {
      await press('1 resolved');
      expect(card().textContent).toContain('Resolved');
      await press('Hide this column');
    }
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
    expect([...card().querySelectorAll('.said-head__who')].map((who) => who.textContent)).toEqual(['Bo Li', 'You', 'Person 1', 'Person 2', 'Bo Li’s agent']);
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
    await press('Share');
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
  it('stay here in a workspace whose comments the server does not have', async () => {
    now = joined([], { comments: 'connected', comments_in: ['two'] });
    await open({ of: 'latere:o-1' });
    expect(text()).not.toMatch(/share|connected|comment server/i);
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
  await press('Retry');
  expect(text()).not.toContain('could not be loaded');
});

describe('without room beside the text', () => {
  const marked = (words: string) => [...document.querySelectorAll<HTMLElement>('mark')].find((el) => el.textContent!.includes(words))!;
  /** The text of the block that a comment stands below. */
  const above = (el: Element) => el.closest('[data-below]')!.previousElementSibling!.textContent;

  it('a comment opens below its line, and a second press closes it', async () => {
    await open({ wide: false });
    expect(card()).toBeUndefined();
    marked('The cart').click();
    await settle();
    expect(card().textContent).toContain('Words of c1');
    expect(above(card())).toContain('The cart is emptied.');
    expect(document.querySelector('[role="dialog"]')).toBeNull();
    marked('The cart').click();
    await settle();
    expect(card()).toBeUndefined();
    expect(document.querySelector('[data-below]')).toBeNull();
  });
  it('it is reached with the keyboard, which stays at its line', async () => {
    await open({ wide: false });
    marked('The cart').focus();
    await key(marked('The cart'), 'Enter');
    await settle();
    expect(card().textContent).toContain('Words of c1');
    expect(document.activeElement).toBe(marked('The cart'));
    expect(marked('The cart').getAttribute('aria-expanded')).toBe('true');
  });
  it('those of a line are together, and Next comment goes through all', async () => {
    threads = [onCart('c1'), onCart('c2', 'given'), onCart('c3', 'answered', { from: 10, to: 10, lines: 'Last.' })];
    await open({ wide: false });
    await press('Next comment');
    expect(cards()).toHaveLength(2);
    expect(above(card())).toContain('The cart is emptied.');
    await press('Next comment');
    expect(cards()).toHaveLength(1);
    expect(above(card())).toContain('Last.');
    await press('Next comment');
    expect(above(card())).toContain('The cart is emptied.');
  });
  it('those that are resolved are shown when they are asked for', async () => {
    threads = [onCart('c1', 'resolved')];
    await open({ wide: false });
    expect(document.querySelector('mark')).toBeNull();
    expect(control('1 resolved').getAttribute('aria-expanded')).toBe('false');
    await press('1 resolved');
    expect(control('1 resolved').getAttribute('aria-expanded')).toBe('true');
    expect(above(card())).toContain('The cart is emptied.');
    expect(card().textContent).toContain('Reopen');
    await press('1 resolved');
    expect(document.querySelector('mark')).toBeNull();
    expect(card()).toBeUndefined();
  });
  it('an answer that is written stays when the comments or the text change', async () => {
    threads = [onCart('c1', 'answered')];
    await open({ wide: false });
    marked('The cart').click();
    await settle();
    await press('Reply');
    await fill(field('Reply', card()), 'My answer');
    await changed();
    expect(textIn(field('Reply', card()))).toBe('My answer');
    threads[0] = { ...threads[0], from: 9, to: 9 };
    server.answers({ 'GET /explorer/file': theText('---\ntitle: x\n---\n\nIntro.\n\nMore.\n\nThe cart is emptied.\nAt midnight.\n\nLast.\n') });
    FakeStream.of('/explorer/file/stream').send('changed', {});
    await vi.waitFor(() => expect(text()).toContain('More.'));
    await settle();
    expect(textIn(field('Reply', card()))).toBe('My answer');
    expect(above(card())).toContain('The cart is emptied.');
  });
  it('the contents open from the bar', async () => {
    await open({ wide: false });
    expect(() => control('Contents'), 'there is one heading at most').toThrow();
    server.answers({ 'GET /explorer/file': theText('Intro.\n\n## One\n\n## Two\n') });
    FakeStream.of('/explorer/file/stream').send('changed', {});
    await vi.waitFor(() => control('Contents'));
    await press('Contents');
    const into = vi.spyOn(Element.prototype, 'scrollIntoView');
    await press('Two', document.querySelector('[role="dialog"]')!);
    expect(into.mock.contexts.map((el) => (el as Element).textContent)).toEqual(['Two']);
    expect(document.querySelector('[role="dialog"]')).toBeNull();
  });
});

describe('on a phone', () => {
  beforeEach(() => { windowIs(390); });

  it('a comment is answered at the foot of the page', async () => {
    threads = [onCart('c1', 'answered', { said: [said('a', 'How small?'), said('b', 'Ten entries.', { agent: true })] })];
    await open({ wide: false, phone: true });
    document.querySelector('mark')!.click();
    await settle();
    await press('Reply');
    await fill(fieldAtFoot()!, 'Make it twenty.');
    await press('Send', atFoot().at(-1));
    expect(server.sent('POST /comments/c1')).toEqual([{ text: 'Make it twenty.' }]);
    expect(fieldAtFoot()).toBeNull();
  });
  it('a new one is written there, and is below its line then', async () => {
    threads.length = 0;
    await open({ wide: false, phone: true });
    await select('The cart is emptied.');
    await press('Comment', atFoot().at(-1));
    await fill(fieldAtFoot()!, 'When?');
    await press('Send', atFoot().at(-1));
    expect(server.sent('POST /comments')).toHaveLength(1);
    expect(document.querySelector('[data-below]')!.textContent).toContain('When?');
  });
  it('one button at the foot sends all that are not sent, before the step of the spec', async () => {
    threads = [onCart('c1'), onCart('c2', 'given'), onCart('c3', 'open', { from: 0, to: 0 })];
    await open({ wide: false, phone: true, spec: { status: 'validated' } });
    expect(atFoot().map(wordsOf)).toEqual(['Send 2 comments']);
    control('Dispatch');
    await press('Send 2 comments', atFoot()[0]);
    expect(server.sent('POST /comments/send')).toEqual([{ threads: ['c1', 'c3'], new: false }]);
    expect(atFoot().map(wordsOf)).toEqual(['Dispatch']);
  });
});
