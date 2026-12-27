import { beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import type { SpecCommentPerson, SpecCommentThread } from '../api/types';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { alerts, control, FakeStream, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textIn } from '../../tests/page';
import { aSpec, aThread, aTree } from '../../tests/specs';
import PlanPage from './PlanPage.vue';

vi.mock('../lib/mermaidRender', () => ({ enhanceMermaid: vi.fn(), watchThemeReinit: vi.fn() }));

const WS = '/home/ada/shop';
const POST = 'POST /spec-comments';
const joined = { server: 'https://wallfacer.example.com', person_id: 'p-1', person: 'Ada', organization: 'Acme' };
let threads: SpecCommentThread[];
let people: Record<string, SpecCommentPerson>;
let unreadable: string[];
let status: Record<string, unknown>;
let answers: Record<string, unknown>;
let server: ReturnType<typeof serve>;
beforeEach(() => {
  threads = [aThread({ line: 3 })];
  people = {};
  unreadable = [];
  status = { available: true, opted_in: true, signed_in: true, connected: true, state: 'connected' };
});

async function open(options: { auth?: boolean; me?: unknown; wide?: boolean } = {}) {
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(options.wide === false ? 500 : 1000);
  const pinia = stores();
  answers = {
    'GET /specs/tree': aTree({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' }), aSpec('specs/b.md', { title: 'Beta' })] }),
    'GET /specs/stale-candidates': { candidates: [] },
    'GET /explorer/task-prompts': [],
    'GET /explorer/file': '---\ntitle: x\n---\n\nIntro.\n\nThe cart is emptied.\n\nLast.\n',
    'GET /api/auth/me': options.me ?? null,
    'GET /api/coordination/status': () => status,
    'GET /spec-comments': () => ({ threads, people, unreadable }),
    [POST]: {},
  };
  server = serve(answers);
  openWorkspace('one', [WS]);
  useConfigStore().$patch({ server: { auth_enabled: options.auth ?? false } as never });
  if (options.me) useAuthStore().$patch({ me: options.me, loaded: true } as never);
  return show(PlanPage, { pinia, at: '/plan?spec=specs/a.md' });
}
const asked = () => server.calls.map((c) => c.call).filter((c) => /comment|coordination/.test(c));
const card = () => document.querySelector<HTMLElement>('article')!;
async function write(text: string, within: ParentNode = card()) {
  await fill(within.querySelector('[role="textbox"]')!, text);
  await press('Send', within);
}

describe('who can comment', () => {
  it('no comment is asked for while nobody is signed in', async () => {
    await open({ auth: true });
    expect(asked()).toEqual(['GET /api/coordination/status']);
    expect(FakeStream.all.some((s) => s.url.includes('spec-comments'))).toBe(false);
    expect(document.body.textContent).toContain('Sign in to comment on specs.');
    expect(() => control(/^Comments/)).toThrow();
  });
  it('somebody who is signed in sees the comments', async () => {
    await open({ auth: true, me: { principal_id: 'me', name: 'Ada' } });
    expect(card().textContent).toContain('Why is that?');
  });
  it('a computer that is connected to a server needs nobody to sign in', async () => {
    status.joined = joined;
    threads = [aThread({ id: 'a', line: 1, author_sub: 'p-1', comments: null }), aThread({ id: 'b', line: 3, author_sub: 'p-2', comments: null })];
    await open({ auth: true, me: null });
    expect(document.body.textContent).not.toContain('Sign in to comment');
    expect([...document.querySelectorAll('article')].map((a) => a.querySelector('.thread__who')!.textContent)).toEqual(['Ada', 'Person 1']);
  });
  it('a computer that is connected while the page is open shows the comments', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    onTestFinished(() => { vi.useRealTimers(); });
    const connected = status;
    status = { available: false, opted_in: false, signed_in: false, connected: false, state: 'no-server' };
    await open({ auth: true });
    expect(card()).toBeNull();
    status = { ...connected, joined };
    vi.advanceTimersByTime(5000);
    await vi.waitFor(() => expect(card()?.textContent).toContain('Why is that?'));
  });
  it.each([['signed out', { auth: true }], ['signed in', { auth: true, me: { principal_id: 'me', name: 'Ada' } }]])('without a server, says what is missing to somebody who is %s', async (_, who) => {
    status = { available: false, opted_in: false, signed_in: false, connected: false, state: 'no-server' };
    await open(who);
    const page = document.body.textContent!;
    expect(page).toContain('this computer is connected to none');
    expect(page).toContain('wallfacer auth login --server <address>');
    expect(page).not.toMatch(/Connecting|Sign in to comment/);
    expect(control('How to connect to a server').getAttribute('href')).toBe('/docs/guide/plan#connecting-to-a-server');
    expect(() => control('Turn on')).toThrow();
    // No stream is opened either, which would be tried again and again.
    expect(asked()).toEqual(['GET /api/coordination/status']);
    expect(FakeStream.all.some((s) => s.url.includes('spec-comments'))).toBe(false);
  });
  it('a server that never shares comments shows none and opens no stream', async () => {
    status = { available: false, opted_in: false, signed_in: false, connected: false };
    await open({ auth: true, me: { principal_id: 'me', name: 'Ada' } });
    expect(document.body.textContent).not.toMatch(/comment/i);
    expect(FakeStream.all.some((s) => s.url.includes('spec-comments'))).toBe(false);
  });
  it('says why the comments on a repository are not here', async () => {
    unreadable = ['github.com/acme/shop'];
    await open();
    expect(document.body.textContent).toContain('Comments on github.com/acme/shop are not here, because the host does not let you read it');
    unreadable = [];
    FakeStream.of('/spec-comments/stream').send('spec-comment', { op: 'sync' });
    await vi.waitFor(() => expect(document.body.textContent).not.toContain('are not here'));
  });
  it('comments that are off can be turned on, and say what that means', async () => {
    status.opted_in = false;
    await open();
    answers['POST /api/coordination/opt-in'] = () => { status.opted_in = true; return {}; };
    expect(document.body.textContent).toContain('the server shares them with everybody in your organization');
    await press('Turn on');
    expect(card().textContent).toContain('Why is that?');
  });
  it('says whom a server of their own shares comments with', async () => {
    status = { ...status, opted_in: false, joined };
    await open();
    expect(document.body.textContent).toContain('the server shares them with everybody in “Acme”');
  });
  it.each([
    ['unauthorized', undefined, 'the comment server refuses your sign-in'], ['connecting', undefined, 'Connecting to the comment server…'],
    ['unauthorized', joined, 'the server no longer knows this computer'], ['signed-out', joined, 'Connect it to the server again'],
  ])('a connection that is %s is told', async (state, joined, text) => {
    status = { ...status, connected: false, state, joined };
    await open();
    expect(document.body.textContent).toContain(text);
  });
});

describe('a thread', () => {
  it('has the names and pictures of the server, also in the answers', async () => {
    status.joined = joined;
    const said = (id: string, author_sub: string) => ({ id, author_sub, body: id, created_at: '2026-12-01T10:00:00Z' }) as never;
    threads = [aThread({ line: 3, author_sub: 'p-2', comments: [said('c1', 'p-2'), said('c2', 'p-1'), said('c3', 'p-3'), said('c4', 'p-9')] })];
    people = { 'p-1': { name: 'Somebody else' }, 'p-2': { name: 'Bo Li', picture: 'https://example.com/bo.png' }, 'p-3': { name: 'Cy' } };
    await open();
    await press(/^Bo Li/);
    expect([...card().querySelectorAll('.thread__who')].map((who) => who.textContent)).toEqual(['Bo Li', 'Ada', 'Cy', 'Person 1']);
    expect(card().querySelector('.thread__head img')!.getAttribute('src')).toBe('https://example.com/bo.png');
  });
  it('tells people apart without showing their IDs', async () => {
    threads = [aThread({ id: 'a', line: 1, author_sub: 'x-1', comments: null }), aThread({ id: 'b', line: 3, author_sub: 'y-2', comments: null }), aThread({ id: 'c', line: 5, author_sub: 'x-1', comments: null })];
    await open();
    expect([...document.querySelectorAll('article')].map((a) => a.querySelector('.thread__who')!.textContent)).toEqual(['Person 1', 'Person 2', 'Person 1']);
    expect(document.body.textContent).not.toContain('x-1');
  });
  it('opens at its card, shows its place, and is answered', async () => {
    await open();
    expect(document.querySelector('mark')!.textContent).toBe('The cart is emptied.');
    document.querySelector<HTMLElement>('mark')!.click();
    await settle();
    expect(document.querySelector('mark')!.classList.contains('is-open')).toBe(true);
    await write('Because of the test.');
    expect(server.sent(POST)).toEqual([{ op: 'reply', spec: 'specs/a.md', thread_id: 't', body: 'Because of the test.' }]);
    expect(textIn(field('Answer', card()))).toBe('');
  });
  it('keeps an answer that was not sent, and says why', async () => {
    await open();
    answers[POST] = new Refusal(502, 'The comment server does not answer.');
    await press(/^Person 1/);
    await write('My answer');
    expect(alerts()[0]).toBe('This was not sent. The comment server does not answer.');
    expect(textIn(field('Answer', card()))).toBe('My answer');
  });
  it('is resolved, and comes back when resolved ones are shown', async () => {
    await open();
    await press(/^Person 1/);
    await press('Resolve');
    expect(server.sent(POST)).toEqual([{ op: 'resolve', spec: 'specs/a.md', thread_id: 't' }]);
    threads = [aThread({ line: 3, resolved: true, status: 'resolved' })];
    FakeStream.of('/spec-comments/stream').send('spec-comment', {});
    await settle();
    expect(card()).toBeNull();
    await press('Comments');
    await press('Resolved');
    expect(card().textContent).toContain('Resolved');
  });
  it('that lost its lines is filed away from the list of those', async () => {
    threads = [aThread({ spec_path: 'specs/b.md', line: 0, orphaned: true, anchor: { exact_text: 'the old words' } as never })];
    await open();
    await press('Review 1 without a place');
    const dialog = document.querySelector('[role="dialog"]')!;
    expect(dialog.textContent).toContain('Beta');
    expect(dialog.textContent).toContain('the old words');
    await press('No longer relevant', dialog);
    expect(server.sent(POST)).toEqual([{ op: 'outdated', spec: 'specs/b.md', thread_id: 't' }]);
  });
});

describe('a comment on a selection', () => {
  it('is sent with the lines that were selected', async () => {
    threads = [];
    await open();
    const words = document.querySelector('[data-source-line="3"]')!.firstChild!;
    const range = document.createRange();
    range.selectNodeContents(words);
    vi.spyOn(window, 'getSelection').mockReturnValue({ rangeCount: 1, isCollapsed: false, getRangeAt: () => range, toString: () => 'The cart is emptied.', removeAllRanges: () => {} } as never);
    document.dispatchEvent(new Event('selectionchange'));
    await vi.waitFor(() => control('Comment'));
    await press('Comment');
    await write('When?', document.querySelector('.reading__side')!);
    expect(server.sent(POST)).toEqual([{ op: 'create', spec: 'specs/a.md', body: 'When?', start_line: 3, end_line: 3 }]);
    expect(document.querySelector('[role="textbox"]')).toBeNull();
  });
});

it('without room beside the text, the comments are in a dialog', async () => {
  await open({ wide: false });
  expect(card()).toBeNull();
  await press('Comments 1');
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Why is that?');
});
