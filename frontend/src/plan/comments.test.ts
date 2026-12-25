import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { SpecCommentThread } from '../api/types';
import { useAuthStore } from '../stores/auth';
import { useConfigStore } from '../stores/config';
import { FakeEventSource, Refusal, alerts, control, press, serve, settle, show, stores } from '../../tests/page';
import { aSpec, aThread, aTree } from '../../tests/specs';
import PlanPage from './PlanPage.vue';

vi.mock('../lib/mermaidRender', () => ({ enhanceMermaid: vi.fn(), watchThemeReinit: vi.fn() }));

const WS = '/home/ada/shop';
const POST = 'POST /api/spec-comments';
let threads: SpecCommentThread[];
let status: Record<string, unknown>;
let answers: Record<string, unknown>;
let server: ReturnType<typeof serve>;
beforeEach(() => {
  threads = [aThread({ line: 3 })];
  status = { available: true, opted_in: true, signed_in: true, connected: true, state: 'connected' };
});

async function open(options: { auth?: boolean; me?: unknown; wide?: boolean } = {}) {
  vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(options.wide === false ? 500 : 1000);
  const pinia = stores();
  answers = {
    'GET /api/specs/tree': aTree({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' }), aSpec('specs/b.md', { title: 'Beta' })] }),
    'GET /api/specs/stale-candidates': { candidates: [] },
    'GET /api/explorer/task-prompts': [],
    'GET /api/explorer/file': '---\ntitle: x\n---\n\nIntro.\n\nThe cart is emptied.\n\nLast.\n',
    'GET /api/auth/me': options.me ?? null,
    'GET /api/coordination/status': () => status,
    'GET /api/spec-comments': () => ({ threads }),
    [POST]: {},
  };
  server = serve(answers);
  useConfigStore().$patch({ server: { workspaces: [WS], auth_enabled: options.auth ?? false } as never });
  if (options.me) useAuthStore().$patch({ me: options.me, loaded: true } as never);
  return show(PlanPage, { pinia, at: '/plan?spec=specs/a.md' });
}
const asked = () => server.calls.map((c) => c.call).filter((c) => /comment|coordination/.test(c));
const card = () => document.querySelector<HTMLElement>('article')!;
async function write(text: string, within: ParentNode = card()) {
  const field = within.querySelector('textarea')!;
  field.value = text;
  field.dispatchEvent(new Event('input', { bubbles: true }));
  await settle();
  await press('Send', within);
}

describe('who can comment', () => {
  it('no comment is asked for while nobody is signed in', async () => {
    await open({ auth: true });
    expect(asked()).toEqual(['GET /api/coordination/status']);
    expect(FakeEventSource.all.some((s) => s.url.includes('spec-comments'))).toBe(false);
    expect(document.body.textContent).toContain('Sign in to comment on specs.');
    expect(() => control(/^Comments/)).toThrow();
  });
  it('somebody who is signed in sees the comments', async () => {
    await open({ auth: true, me: { principal_id: 'me', name: 'Ada' } });
    expect(card().textContent).toContain('Why is that?');
  });
  it.each([['signed out', { auth: true }], ['signed in', { auth: true, me: { principal_id: 'me', name: 'Ada' } }]])('without a comment server, says what is missing to somebody who is %s', async (_, who) => {
    status = { available: false, opted_in: false, signed_in: false, connected: false, state: 'no-server' };
    await open(who);
    const page = document.body.textContent!;
    expect(page).toContain('Comments on specs need a comment server');
    expect(page).toContain('WALLFACER_COORDINATION_URL');
    expect(page).not.toMatch(/Connecting|Sign in to comment/);
    expect(control('How to run a comment server').getAttribute('href')).toBe('/docs/guide/plan#running-a-comment-server');
    expect(() => control('Turn on')).toThrow();
    // No stream is opened either, which would be tried again and again.
    expect(asked()).toEqual(['GET /api/coordination/status']);
    expect(FakeEventSource.all.some((s) => s.url.includes('spec-comments'))).toBe(false);
  });
  it('a server that never shares comments shows none and opens no stream', async () => {
    status = { available: false, opted_in: false, signed_in: false, connected: false };
    await open({ auth: true, me: { principal_id: 'me', name: 'Ada' } });
    expect(document.body.textContent).not.toMatch(/comment/i);
    expect(FakeEventSource.all.some((s) => s.url.includes('spec-comments'))).toBe(false);
  });
  it('comments that are off can be turned on, and say what that means', async () => {
    status.opted_in = false;
    await open();
    answers['POST /api/coordination/opt-in'] = () => { status.opted_in = true; return {}; };
    expect(document.body.textContent).toContain('the comment server shares them with everybody in your organization');
    await press('Turn on');
    expect(card().textContent).toContain('Why is that?');
  });
  it.each([['unauthorized', 'the comment server refuses your sign-in'], ['connecting', 'Connecting to the comment server…']])('a connection that is %s is told', async (state, text) => {
    status = { ...status, connected: false, state };
    await open();
    expect(document.body.textContent).toContain(text);
  });
});

describe('a thread', () => {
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
    expect(card().querySelector('textarea')!.value).toBe('');
  });
  it('keeps an answer that was not sent, and says why', async () => {
    await open();
    answers[POST] = new Refusal(502, 'The comment server does not answer.');
    await press(/^P1 ?Person 1/);
    await write('My answer');
    expect(alerts()[0]).toBe('This was not sent. The comment server does not answer.');
    expect(card().querySelector('textarea')!.value).toBe('My answer');
  });
  it('is resolved, and comes back when resolved ones are shown', async () => {
    await open();
    await press(/^P1 ?Person 1/);
    await press('Resolve');
    expect(server.sent(POST)).toEqual([{ op: 'resolve', spec: 'specs/a.md', thread_id: 't' }]);
    threads = [aThread({ line: 3, resolved: true, status: 'resolved' })];
    FakeEventSource.of('/api/spec-comments/stream').send('spec-comment', {});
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
    expect(document.querySelector('textarea')).toBeNull();
  });
});

it('without room beside the text, the comments are in a dialog', async () => {
  await open({ wide: false });
  expect(card()).toBeNull();
  await press('Comments 1');
  expect(document.querySelector('[role="dialog"]')!.textContent).toContain('Why is that?');
});
