import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { alerts, control, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, wordsOf } from '../../../tests/page';
import { aChat } from '../../../tests/chat';
import { aFile, aKept, drop, keeping, listed } from '../../../tests/files';
import { settingsWith } from '../../../tests/models';
import { aTask, toTask } from '../../../tests/task';
import type { TaskEvent, TaskRecord } from '../../api/types';
import { useChatStore } from '../../chat/chats';
import { useConfigStore } from '../../stores/config';
import { useTaskStore } from '../../stores/tasks';
import { useDialogStore } from '../../ui/dialog';
import { useToastStore } from '../../ui/toast';
import TaskDialogs from '../TaskDialogs.vue';
import { useReplyStore } from './reply';
import TaskDialog from './TaskDialog.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});

const says = () => document.body.textContent!.replace(/\s+/g, ' ');
const tabs = () => [...document.querySelectorAll('[role="tab"]')].map((t) => `${t.getAttribute('aria-selected') === 'true' ? '*' : ''}${t.textContent!.trim()}`);
const actions = () => [...document.querySelectorAll('.side__actions button')].map((b) => b.textContent!.trim());
const fact = (name: string) => [...document.querySelectorAll('dt')].find((d) => d.textContent === name)?.nextElementSibling?.textContent?.replace(/\s+/g, ' ').trim();

let id = 0;
const event = (event_type: string, data: unknown, created_at = '2026-12-25T10:00:00Z') => ({ id: ++id, task_id: 't1', event_type, data, created_at }) as unknown as TaskEvent;
const PATCH = 'diff --git a/greeting.go b/greeting.go\n--- a/greeting.go\n+++ b/greeting.go\n@@ -1,2 +1,2 @@\n package main\n-old\n+new\n';

/** Shows the dialog as a page does, which keeps the tab. */
async function open(over: Partial<TaskRecord> = {}, answers: Record<string, unknown> = {}, tab = '') {
  const task = aTask({ status: 'waiting', turns: 1, session_id: 's', ...over } as never) as TaskRecord;
  const store = useTaskStore();
  store.put(task);
  const at = `/tasks/${task.id}`;
  const server = serve({
    [`GET ${at}/events`]: [], [`GET ${at}/spans`]: { spans: [] }, [`GET ${at}/turn-usage`]: [], [`GET ${at}/commits`]: [],
    [`GET ${at}/diff`]: { diff: '', behind_counts: {} }, [`GET ${at}/oversight`]: { status: 'pending' }, [`GET ${at}/pr`]: { repository: '', branch: '', branch_on_github: false, pull_request: null }, [`GET ${at}/shipping`]: { ways: [] }, [`GET ${at}/review/transcript`]: { session_id: '', running: false, forks: [] },
    ...answers,
  });
  const close = vi.fn();
  const { router } = await show(defineComponent(() => {
    const shown = ref(tab);
    return () => [
      h(TaskDialog, { task: (store.find(task.id) ?? task) as TaskRecord, tab: shown.value, 'onUpdate:tab': (t: string) => { shown.value = t; }, onClose: close }),
      h(TaskDialogs),
    ];
  }), { pinia });
  return { server, close, task, router };
}

describe('the open task', () => {
  it('says why the work did not land, with the words of git', async () => {
    const stop = { problem: 'refused' as const, text: 'The remote of tally does not take the push to main.', detail: 'remote: main is protected' };
    await open({ landing: { accepted_at: '', stop } });
    expect(says()).toContain('The remote refused it');
    expect(says()).toContain(stop.text);
    expect(document.querySelector('.landing pre')!.textContent).toBe(stop.detail);
  });

  it('shows the files that came with its prompt', async () => {
    await open({ files: [aKept('f1', 'server.log')] }, {}, 'overview');
    expect(document.querySelector('[aria-label="Files that came with the prompt"] a')!.getAttribute('href')).toBe('/api/o/local/w/one/tasks/t1/files/server.log');
  });

  it('says which note it comes from, also when that was deleted', async () => {
    await open({ note_id: 'n1' }, { 'GET /notes/n1': { id: 'n1', title: 'Weekly planning' } });
    expect(fact('Comes from')).toBe('Weekly planning');
    expect(control('Weekly planning').getAttribute('href')).toBe('/notes/n1');
    document.body.replaceChildren();
    await open({ note_id: 'n1' }, { 'GET /notes/n1': new Refusal(404, 'There is no such note.') });
    expect(fact('Comes from')).toBe('A note that was deleted');
  });

  it('names the chat that it comes from, and opens it', async () => {
    const chats = { 'GET /agent/sessions': { threads: [aChat('a'), aChat('b', 'What to do next')], active_id: 'a', busy_thread_id: '' } };
    const { router } = await open({ from_chat: { chat: 'b', proposal: 'p' } }, chats);
    expect(fact('Comes from')).toBe('What to do next');
    await press('What to do next');
    expect(router.currentRoute.value.path).toBe('/chat');
    expect(useChatStore().open).toBe('b');
  });

  it('says when the chat that it comes from was deleted', async () => {
    await open({ from_chat: { chat: 'c', proposal: 'p' } }, { 'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: '' } });
    expect(fact('Comes from')).toBe('A chat that was deleted');
  });

  it('links to the issue that it resolves, and to the error that it repairs', async () => {
    const url = 'https://github.com/acme/app/issues/12';
    openWorkspace('one', ['/srv/app'], { github: ['https://github.com/acme/app'] });
    await open({ about: { kind: 'issue', source: 'acme/app', id: '12', title: 'The wrong week', url, closes: true } });
    expect(fact('Issue')).toContain('Closes when the work is on the default branch');
    expect(control('#12 The wrong week').getAttribute('href')).toBe(url);
    document.body.replaceChildren();
    await open({ about: { kind: 'error', source: 's1', id: '4107', title: 'week is undefined', url: 'https://sentry.example/4107' } });
    expect(fact('Repairs')).toBe('week is undefined');
  });

  it('settles there what keeps the work from landing', async () => {
    let questions: object[] = [{ folder: '/code/tally', branch: 'main', here: 1, remote: 2 }];
    const { server } = await open({ status: 'committing', targets: { '/code/tally': 'main' }, landing: { accepted_at: new Date().toISOString(), in: { '/code/tally': { place: 1, held: true } } } }, {
      'GET /git/line-questions': () => ({ questions }), 'POST /git/line-questions': () => { questions = []; return {}; },
    });
    expect(says()).toContain('Accepted just now');
    expect(actions()).toEqual(['Take out']);
    expect(says()).toContain('Nothing lands on main: it has 1 commit here that is not on the remote, which has 2 others.');
    await press('Rebase my commits');
    expect(server.sent('POST /git/line-questions')).toEqual([{ folder: '/code/tally' }]);
    expect(says()).not.toContain('Nothing lands on main');
  });

  it('leads to its spec, in the folder that the spec is in', async () => {
    openWorkspace('one', ['/api', '/web']);
    await open({ spec_source_path: 'specs/login.md', spec_source_folder: '/web' });
    expect(control('login').getAttribute('href')).toBe('/plan?spec=specs/login.md&folder=/web');
  });

  it('leads to its spec by the path alone, when the folder is not part of the workspace any more', async () => {
    openWorkspace('one', ['/api', '/new']);
    await open({ spec_source_path: 'specs/login.md', spec_source_folder: '/web' });
    expect(control('login').getAttribute('href')).toBe('/plan?spec=specs/login.md');
  });

  it('shows what goes on while an agent works, and what it said once it has stopped', async () => {
    await open({ status: 'in_progress' });
    expect(tabs()).toEqual(['Overview', '*Activity', 'Changes', 'Verification', 'History', 'Timeline']);
    useTaskStore().put(aTask({ id: 't1', status: 'waiting', turns: 1 }));
    await settle();
    expect(tabs()[0]).toBe('*Overview');
  });

  it('runs the app while there is a working copy', async () => {
    const copy = { worktree_paths: { '/srv/app': '/copy' } };
    await open({ ...copy, status: 'in_progress' });
    expect(tabs()).toEqual(['Overview', '*Activity', 'Changes', 'Preview', 'Verification', 'History', 'Timeline']);
    useTaskStore().put(aTask({ id: 't1', status: 'done', turns: 1, ...copy })); // it has landed
    await settle();
    expect(tabs()).not.toContain('Preview');
  });

  it('begins each tab at its top, also where all share one scrolling pane', async () => {
    await open();
    const pane = document.querySelector('.open-task')!;
    pane.scrollTop = 300;
    await press('Changes');
    expect(pane.scrollTop).toBe(0);
  });

  it('keeps the focus on the selected tab when the page takes a moment to change it', async () => {
    useTaskStore().put(aTask({ status: 'waiting', turns: 1 }));
    serve({});
    const shown = ref('overview');
    await show(defineComponent(() => () => h(TaskDialog, {
      task: useTaskStore().find('t1') as TaskRecord, tab: shown.value,
      // As the address does it, which changes after the guards of the router.
      'onUpdate:tab': (t: string) => { setTimeout(() => { shown.value = t; }, 0); },
    })), { pinia });
    document.querySelector<HTMLElement>('[aria-selected="true"]')!.focus();
    await key(document.activeElement!, 'ArrowRight');
    expect(document.activeElement?.textContent?.trim()).toBe('Activity');
  });

  it('shows on the overview and the verification only what belongs to the present attempt', async () => {
    const events = [
      event('span_start', { phase: 'agent_turn', label: 'implementation_1' }), event('output', { result: 'An old answer' }),
      event('span_start', { phase: 'agent_turn', label: 'test_2' }), event('output', { result: 'An old report' }),
    ];
    await open({
      status: 'backlog', turns: 0, retry_history: [{ retired_at: '2026-12-25T11:00:00Z', prompt: 'P', status: 'failed', turns: 2, cost_usd: 0 }],
    } as never, { 'GET /tasks/t1/events': events });
    expect(says()).not.toContain('An old answer');
    await press('Verification');
    expect(says()).not.toContain('An old report');
    await press('History');
    expect(says()).toContain('An old answer');
  });

  it('does not open the editor again for a task that has come back from the trash', async () => {
    await open({ status: 'backlog', turns: 0 }, { 'GET /api/flows': [] });
    await press('Edit');
    expect(says()).toContain('Edit the task');
    const store = useTaskStore();
    store.remove('t1');
    await settle();
    store.put(aTask());
    await settle();
    expect(says()).not.toContain('Edit the task');
  });

  it('names the limit at which the agent stopped', async () => {
    await open({ failure_category: 'budget_exceeded', max_cost_usd: 5, max_input_tokens: 10, usage: { input_tokens: 12, output_tokens: 0, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 1 } } as never);
    expect(says()).toContain('The agent stopped at its limit of tokens.');
  });

  it('calls the fleet by its name', async () => {
    await open({ flow_id: 'crew-2' }, { 'GET /api/flows': [{ slug: 'crew-2', name: 'The crew', steps: [] }] });
    expect(fact('Fleet')).toBe('The crew');
  });

  it('names a commit in full where its line is cut off', async () => {
    const commit = { repository: '/work/app', hash: 'a1b2c3d4', subject: 'oauth: sign in with a device code', author: 'Ada', authored_at: '2026-12-25T10:00:00Z', attempt: 1, turn: 1, patch: PATCH };
    await open({ status: 'done' }, { 'GET /tasks/t1/commits': [commit] }, 'changes');
    expect(document.querySelector(`[title="${commit.subject}"]`)?.textContent).toBe(commit.subject);
  });

  it('stays on the tab that was asked for', async () => {
    await open({ status: 'in_progress' }, {}, 'events');
    expect(tabs()).toContain('*History');
    useTaskStore().put(aTask({ id: 't1', status: 'waiting', turns: 1 }));
    await settle();
    expect(tabs()).toContain('*History');
  });

  it('has only two tabs while nobody has worked on it', async () => {
    await open({ status: 'backlog', turns: 0 }, {}, 'changes');
    expect(tabs()).toEqual(['*Overview', 'History']);
  });

  it('goes through its tabs with the arrow keys', async () => {
    await open();
    await key(document.querySelector('[aria-selected="true"]')!, 'ArrowRight');
    expect(tabs()[1]).toBe('*Activity');
    expect(document.activeElement?.textContent?.trim()).toBe('Activity');
    await key(document.activeElement!, 'ArrowLeft');
    await key(document.activeElement!, 'ArrowLeft');
    expect(tabs()[5]).toBe('*Timeline');
  });

  it('says so when its history cannot be loaded', async () => {
    await open({}, { 'GET /tasks/t1/events': new Refusal(500, 'The file is damaged.') });
    expect(alerts()[0]).toContain('The history of the task could not be loaded, so parts of it may be missing here. The file is damaged.');
  });

  it('offers to take it out of the trash, and nothing else', async () => {
    const { server } = await open({ status: 'done', deleted_at: '2026-12-20T10:00:00Z', purge_at: '2026-12-27T10:00:00Z' } as never, { 'PATCH /tasks/t1': aTask({ status: 'done' }) });
    expect(says()).toMatch(/In the trash since Dec 20, .*, and gone for good after Dec 27/);
    expect(actions()).toEqual(['Restore']);
    await press('Restore');
    expect(server.sent('PATCH /tasks/t1')).toEqual([{ deleted: false }]);
  });
});

describe('what the agent said', () => {
  const answered = [event('output', { result: 'It greets **you**.', stop_reason: 'end_turn' })];

  it('stands above the field for the next message, which goes to the agent', async () => {
    const { server } = await open({}, { 'GET /tasks/t1/events': answered, 'POST /tasks/t1/feedback': aTask({ status: 'in_progress' }) });
    expect(document.querySelector('.overview__answer strong')?.textContent).toBe('you');
    expect((control('Send') as HTMLButtonElement).disabled).toBe(true);
    await fill(document.querySelector('[aria-label="Message to the agent"]')!, 'Shorter, please');
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Shorter, please' }]);
  });

  it('is not said twice when it is the error', async () => {
    const error = 'API Error: overloaded';
    await open({ status: 'failed', failure_category: 'agent_error' } as never, {
      'GET /tasks/t1/events': [event('output', { result: error }), event('error', { error })],
    });
    expect(says()).toContain('The agent reported an error. Resume lets the agent go on where it was');
    expect(says().split(error)).toHaveLength(2);
  });
});

describe('messages to the agent', () => {
  const box = () => document.querySelector<HTMLElement>('[aria-label="Message to the agent"]')!;
  const unread = () => document.querySelector('[aria-label="Messages that wait"]')?.textContent?.replace(/\s+/g, ' ') ?? '';
  const working = { status: 'in_progress', turns: 2 } as const;

  it('are sent while it works, and shown until it reads them', async () => {
    const { server } = await open(working, { 'POST /tasks/t1/feedback': { status: 'waits' } }, 'overview');
    await fill(box(), 'Use port 80');
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Use port 80' }]);
    expect(textIn(box())).toBe('');
    useTaskStore().put(aTask({ ...working, inbox: [toTask('m0', 'Read already', { turn: 2 }), toTask('m1', 'Use port 80')] }));
    await settle();
    expect(unread()).toContain('Read after this turn.');
    expect(unread()).toContain('Use port 80');
    expect(unread()).not.toContain('Read already');
    useTaskStore().put(aTask({ ...working, turns: 3, inbox: [toTask('m1', 'Use port 80', { turn: 3 })] }));
    await settle();
    expect(unread()).toBe('');
  });

  it('can begin with a ready text', async () => {
    await open(working, {}, 'overview');
    await fill(box(), '/und');
    await key(box(), 'Tab');
    expect(textIn(box())).toBe('Take back everything that the task did not ask for, and say what it was. ');
  });

  it('can be changed and cancelled until then', async () => {
    const at = 'DELETE /tasks/t1/messages';
    const { server } = await open({ ...working, inbox: [toTask('m1', 'Use port 80')] }, {
      [`${at}/m1`]: { status: 'ok' }, [`${at}/m2`]: new Refusal(409, 'The agent has this message already, or it was taken back.', 'task_message_gone'),
    }, 'overview');
    await fill(box(), 'And log it');
    await press('Edit the message');
    expect(server.calls.filter((c) => c.call === `${at}/m1`)).toHaveLength(1);
    expect(textIn(box())).toBe('Use port 80\n\nAnd log it');
    useTaskStore().put(aTask({ ...working, inbox: [toTask('m2', 'Too late')] }));
    await settle();
    await press('Cancel the message');
    expect(useToastStore().toasts.map((t) => t.message).join()).toContain('The message was not taken back. The agent has this message already');
    expect(textIn(box())).not.toContain('Too late');
  });

  it('can be a file alone, which is in the field again when the message is changed', async () => {
    const { server } = await open(working, { ...keeping(), 'POST /tasks/t1/feedback': { status: 'waits' }, 'DELETE /tasks/t1/messages/m1': { status: 'ok' } }, 'overview');
    await drop(box(), { files: [aFile('wanted.png', 'x', 'image/png')] });
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: '', files: ['f1'] }]);
    expect(listed('Files that go with the text')).toEqual([]);
    useTaskStore().put(aTask({ ...working, inbox: [toTask('m1', '', { files: [aKept('f1', 'wanted-2.png', 'image/png')] })] }));
    await settle();
    expect(document.querySelector('[aria-label="Files that go with the message"] a')!.getAttribute('href')).toBe('/api/o/local/w/one/tasks/t1/files/wanted-2.png');
    await press('Edit the message');
    expect(listed('Files that go with the text')).toEqual(['wanted-2.png']);
    pinia = stores(); // the page is loaded again
    expect(useReplyStore().of('t1').files.map((f) => f.id)).toEqual(['f1']);
  });

  it('can stop the turn, so that they are read now', async () => {
    const { server } = await open({ ...working, inbox: [toTask('m1', 'Stop that')] }, { 'POST /tasks/t1/stop': { status: 'stopping' } }, 'overview');
    await press('Stop and read now');
    expect(server.calls.filter((c) => c.call === 'POST /tasks/t1/stop')).toHaveLength(1);
    expect((control('Stopping…') as HTMLButtonElement).disabled).toBe(true);
  });

  it('of Wallfacer itself are shown with its name, and stay', async () => {
    await open({ inbox: [toTask('m1', 'The greeting is missing', { from: { kind: 'wallfacer' }, about: 'test' })] });
    expect(unread()).toContain('Read with your next message.');
    expect(unread()).toContain('From Wallfacer');
    expect(() => control('Edit the message')).toThrow();
  });

  it('are taken by no task that was cancelled, or has not begun', async () => {
    await open({ status: 'cancelled' }, {}, 'overview');
    expect(box()).toBeNull();
    useTaskStore().put(aTask({ status: 'backlog' }));
    await settle();
    expect(box()).toBeNull();
  });

  it('let a task that is done go on', async () => {
    const { server } = await open({ status: 'done' }, { 'POST /tasks/t1/feedback': { status: 'resumed' } }, 'overview');
    await fill(box(), 'And the docs');
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'And the docs' }]);
  });
});

describe('messages of other tasks', () => {
  const unread = () => document.querySelector('[aria-label="Messages that wait"]')?.textContent?.replace(/\s+/g, ' ') ?? '';
  const link = (name: string) => [...document.querySelectorAll('a')].find((a) => a.textContent === name)?.getAttribute('href');
  const question = toTask('m1', 'Is it Find now?', { from: { kind: 'task', task: 't2', name: 'Use the store' }, asks: true, aside: true });

  it('are shown with a link to the task, until there is room', async () => {
    await open({ inbox: [question] }, {}, 'overview');
    expect(unread()).toContain('Read as soon as there is room.');
    expect(unread()).toContain('Question from Use the store');
    expect(link('Use the store')).toBe('/board?task=t2');
    expect(() => control('Cancel the message')).toThrow();
  });

  it('wait for the person after some turns', async () => {
    await open({ inbox: [question], alone: 5 }, {}, 'overview');
    expect(unread()).toContain('Paused after 5 turns without you. Read with your next message.');
    expect(says()).toContain('Paused after 5 turns without you1 unread message');
  });

  it('say whom the task waits for', async () => {
    await open({ asked: [{ id: 'm2', task: 't3', name: 'Rename the store', asked: '' }] }, {}, 'overview');
    expect(says()).toContain('Waits for an answer from “Rename the store”');
    expect(document.querySelector('.side__rest ul')?.textContent?.replace(/\s+/g, ' ')).toContain('Rename the storeNo answer yet');
  });

  it('are in the history, with what the agent wrote itself', async () => {
    const at = { kind: 'task', task: 't3', name: 'Rename the store' };
    await open({}, { 'GET /tasks/t1/events': [
      event('letter', { id: 'm2', to: at, asks: true, text: 'Is it Find now?' }), event('letter', { id: 'm2', to: at, asks: true, text: 'Is it Find now?' }),
      event('message', { id: 'm3', from: at, answers: 'm2', text: 'It is.' }), event('letter', { id: 'm4', to: { kind: 'task', task: 't4567890a' }, text: 'Thanks' }),
      event('message', { id: 'm5', from: { kind: 'wallfacer' }, text: 'It was cancelled.' }),
    ] }, 'events');
    const said = [...document.querySelectorAll('.history li:not(.history__day) > div')].map((d) => d.textContent!.replace(/\s+/g, ' ').trim());
    expect(said).toEqual([
      'Message from WallfacerIt was cancelled.', 'The agent wrote to Task t4567890Thanks', 'Answer from Rename the storeIt is.', 'The agent asked Rename the storeIs it Find now?',
    ]);
    expect(link('Rename the store')).toBe('/board?task=t3');
  });
});

describe('a task that goes on after its work has landed', () => {
  const merges = [{ at: '2026-12-24T10:00:00Z', commits: { '/srv/app': 'abcdef1234' } }, { at: '2026-12-25T10:00:00Z', commits: { '/srv/app': '1234567890' } }];

  it('lists each time, and tells old changes from new ones', async () => {
    await open({ status: 'waiting', merges: merges.slice(0, 1) }, { 'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} } }, 'changes');
    expect(says()).toContain('Changed since it last landed');
    expect(fact('Landed')).toMatch(/^Dec 24/);
    useTaskStore().put(aTask({ status: 'done', merges }));
    await settle();
    expect(document.querySelectorAll('dd [title^="app: "]')).toHaveLength(2);
  });

  it('says nothing more of a task that has landed once', async () => {
    await open({ status: 'done', merges: merges.slice(0, 1) }, { 'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} } }, 'changes');
    expect(says()).toContain('Changed files');
    expect(fact('Landed')).toBeUndefined();
  });
});

describe('the changes', () => {
  it('take comments on lines, which go with the message and lead back to their line', async () => {
    const { server } = await open({}, {
      'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} }, 'POST /tasks/t1/feedback': aTask({ status: 'in_progress' }),
    }, 'changes');
    await press('Comment on line 2');
    await fill(field('Comment on line 2'), 'Not this word');
    await press('OK', document.querySelector('.diff-comment')!);
    await press('Overview');
    expect(says()).toContain('Not this word');
    await press('greeting.go:2');
    expect(tabs()[2]).toBe('*Changes');
    expect(document.querySelector('.diff-line.is-target')).toBeTruthy();
    await press('Overview');
    await press('Send with 1 comment');
    const [{ message }] = server.sent('POST /tasks/t1/feedback') as { message: string }[];
    expect(message).toContain('greeting.go');
    expect(message).toContain('Not this word');
  });

  it('take none when nobody would read them', async () => {
    await open({ status: 'cancelled' }, { 'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} } }, 'changes');
    expect(says()).toContain('greeting.go');
    expect(document.querySelector('.diff-line__add')).toBeNull();
  });
});

describe('the verification', () => {
  it('shows what the test found', async () => {
    await open({ last_test_result: 'fail', criteria: 'It greets' } as never, {
      'GET /tasks/t1/events': [
        event('span_start', { phase: 'agent_turn', label: 'implementation_1' }), event('output', { result: 'The work' }),
        event('span_start', { phase: 'agent_turn', label: 'test_2' }), event('output', { result: 'It does not greet' }),
      ],
    }, 'verification');
    expect(says()).toContain('Failed');
    expect(says()).toContain('What it checks: It greets');
    expect(document.querySelector('.verification__report')!.textContent).toContain('It does not greet');
    expect(document.querySelector('.verification__report')!.textContent).not.toContain('The work');
    expect(says()).toContain('The result has not been reviewed.');
  });

  it('shows how a review ended, and what was said in it', async () => {
    await open({ review_outcome: 'attacks', review_unresolved: 1, review_headline: 'An empty name is not handled' } as never, {
      'GET /tasks/t1/review/transcript': {
        session_id: 'r', running: false, config: { forks: 1, max_rounds: 3, cost_cap: 0, author: 'openai', critics: ['openai'] },
        outcome: { termination: 'max-turn', total_attacks: 2, by_status: {}, wall_seconds: 90, tokens: 1200 },
        forks: [{ index: 0, rounds: [{ round: 1, role: 'critic', body: 'What about no name?', ts: '2026-12-25T10:00:00Z' }] }],
      },
    }, 'verification');
    expect(says()).toContain('1 problem still stands.');
    expect(says()).toContain('An empty name is not handled');
    expect(says()).toContain('1 critic (OpenAI) and the author of the work (OpenAI), up to 3 rounds.');
    expect(says()).toContain('All rounds were used. · 2 problems raised');
    expect(says()).toContain('What about no name?');
  });
});

describe('beside the task', () => {
  it('stand the tasks that take its work back, and whose work it takes back', async () => {
    const other = useTaskStore();
    other.put(aTask({ id: 't2', title: 'Take back: Greeting', status: 'committing', takes_back: 't1' }));
    await open({ status: 'done', takes_back: 't0' }, { 'GET /tasks/t0': aTask({ id: 't0', title: 'Hello', status: 'done' }) });
    const list = (title: string) => wordsOf([...document.querySelectorAll('h3')].find((h) => h.textContent === title)!.closest('section')!);
    expect(list('Taken back by')).toBe('Taken back byTake back: GreetingNot done');
    expect(list('Takes back')).toBe('Takes backHelloDone');
  });

  it('stand its facts', async () => {
    await open({
      model_override: 'claude-opus-4-6', branch_name: 'task/1', worktree_paths: { '/home/me/greeting': '/w' }, max_cost_usd: 2, tags: ['priority:high'],
      usage: { input_tokens: 1000, output_tokens: 2000, cache_read_input_tokens: 9000, cache_creation_input_tokens: 0, cost_usd: 1.5 },
    } as never);
    expect(fact('Model')).toBe('Opus 4.6');
    expect(fact('Tokens')).toMatch(/^10k in, 9k cached\s*2k out$/);
    expect(fact('Cost')).toBe('$1.50 of $2.00');
    expect(document.querySelector('.side__bar i')!.className).toBe('is-mid');
    expect(fact('Folder')).toBe('greeting');
    expect(fact('Tags')).toBe('priority:high');
    expect(says()).not.toContain('Pull request');
  });
});

it('says which rule holds the task, and goes on with a reason', async () => {
  const held = { rule: 'task_cost', text: 'In Acme a task costs at most $5.' } as const;
  let asked = 0;
  const { server } = await open({ status: 'waiting', session_id: 's', held }, {
    'POST /tasks/t1/resume': () => (asked++ ? { status: 'resumed' } : new Refusal(409, 'The rules hold the task.', 'rule_held', { rule: 'task_cost', excusable: true, why: held.text })),
  });
  expect(says()).toContain('In Acme a task costs at most $5. No agent works on it until that is different, or you say why it goes on.');
  expect(actions()[0]).toBe('Resume');
  await press('Resume');
  useDialogStore().setPromptValue('nearly done');
  useDialogStore().accept();
  await settle();
  expect(server.sent('POST /tasks/t1/resume')).toEqual([{}, { anyway: [{ rule: 'task_cost', reason: 'nearly done' }] }]);
});

describe('a task at its limit', () => {
  const limit = () => document.querySelector<HTMLInputElement>('.limits input')!;

  it('is given more money, and goes on', async () => {
    const { server } = await open({
      max_cost_usd: 1, failure_category: 'budget_exceeded', usage: { input_tokens: 1, output_tokens: 1, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 1.2 },
    } as never, { 'PATCH /tasks/t1': aTask({ status: 'waiting' }), 'POST /tasks/t1/resume': { status: 'resumed' } });
    expect(says()).toContain('The agent stopped at its limit of $1.00.');
    expect(actions()[0]).toBe('Raise the limit');
    await press('Raise the limit');
    expect(limit().value).toBe('2.2');
    await fill(limit(), '1.1');
    expect((control('Raise and resume') as HTMLButtonElement).disabled).toBe(true);
    await fill(limit(), '');
    await press('Raise and resume');
    expect(server.sent('PATCH /tasks/t1')).toEqual([{ max_cost_usd: 0, max_input_tokens: 0 }]);
    expect(server.sent('POST /tasks/t1/resume')).toHaveLength(1);
    expect(document.querySelector('.limits')).toBeNull();
  });

  it('counts what came from the cache against the limit of tokens, as the server does', async () => {
    await open({
      max_input_tokens: 1000, failure_category: 'budget_exceeded', usage: { input_tokens: 100, output_tokens: 1, cache_read_input_tokens: 800, cache_creation_input_tokens: 200, cost_usd: 0.1 },
    } as never);
    await press('Raise the limit');
    expect(limit().value).toBe('2100');
    await fill(limit(), '1100');
    expect((control('Raise and resume') as HTMLButtonElement).disabled).toBe(true);
  });

  it('is given more time, and says when that fails', async () => {
    const { server } = await open({ status: 'failed', failure_category: 'timeout', timeout: 30 } as never, {
      'PATCH /tasks/t1': aTask({ status: 'failed' }), 'POST /tasks/t1/resume': new Refusal(409, 'Too many tasks run.', 'parallel_limit'),
    });
    await press('Raise the limit');
    await press('Raise and resume');
    expect(server.sent('PATCH /tasks/t1')).toEqual([{ timeout: 60 }]);
    expect(alerts().join()).toContain('The task does not go on. Too many tasks run.');
    expect(document.querySelector('.limits')).toBeTruthy();
  });
});

describe('the history', () => {
  it('is told day by day, the latest first, with earlier attempts', async () => {
    const now = new Date();
    await open({ retry_history: [{ retired_at: now.toISOString(), prompt: 'P', status: 'failed', result: 'Half of it', turns: 2, cost_usd: 0.5, failure_category: 'timeout' }] } as never, {
      'GET /tasks/t1/events': [
        event('state_change', { from: '', to: 'backlog', trigger: 'user' }, `${now.getFullYear()}-12-01T10:00:00Z`),
        event('feedback', { message: 'Shorter' }, `${now.getFullYear()}-12-03T10:00:00Z`),
      ],
    }, 'events');
    expect([...document.querySelectorAll('.history__day')].map((d) => d.textContent)).toEqual(['Dec 3', 'Dec 1']);
    expect([...document.querySelectorAll('.history li:not(.history__day) > div')].map((d) => d.textContent!.trim())).toEqual(['Message to the agentShorter', 'Created']);
    expect(says()).toMatch(/Attempt 1 ?Failed: .* ?2 turns · \$0.50/);
  });
});

describe('a message in the history', () => {
  it('has its files, also when there are two without a text', async () => {
    const message = (id: string, name: string) => event('message', { id, from: { kind: 'person' }, text: '', files: [aKept(id, name)] });
    await open({}, { 'GET /tasks/t1/events': [message('m1', 'a.txt'), message('m2', 'b.txt')] }, 'events');
    expect(listed('Files that came with the message')).toEqual(['b.txt', 'a.txt']);
  });
});

describe('the timeline', () => {
  it('shows each step once, with what it cost', async () => {
    const span = (phase: string, label: string, from: number, to: number) => ({ phase, label, started_at: new Date(from).toISOString(), ended_at: new Date(to).toISOString(), duration_ms: to - from });
    await open({ status: 'done' }, {
      'GET /tasks/t1/spans': { spans: [span('agent_turn', 'implementation_1', 1000, 61_000), span('commit', 'cleanup', 70_000, 71_000), span('worktree_cleanup', 'worktree_cleanup', 70_000, 71_000)] },
      'GET /tasks/t1/turn-usage': [{ turn: 1, timestamp: new Date(61_000).toISOString(), cost_usd: 0.42, sub_agent: 'implementation' }],
    }, 'timeline');
    expect([...document.querySelectorAll('.timeline li')].map((li) => [...li.querySelectorAll('span')].map((s) => s.textContent!.trim()).filter(Boolean))).toEqual([['Turn 1', '1m', '$0.42'], ['Remove the working copy', '1s']]);
    expect(fact('Worked for')).toBe('1m 1s');
  });
});
