import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { alerts, aWorkspace, control, FakeStream, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, textsIn, wordsOf, type Answers } from '../../../tests/page';
import { aChat } from '../../../tests/chat';
import { aThread, commentsOnTask, said } from '../../../tests/comments';
import { aFile, aKept, drop, keeping, listed } from '../../../tests/files';
import { settingsWith } from '../../../tests/models';
import { aTask, historyOf, toTask } from '../../../tests/task';
import type { TaskEvent, TaskRecord } from '../../api/types';
import type { CommentThread, EventType, Remark } from '../../api/types.gen';
import { useChatStore } from '../../chat/chats';
import { usePreviews } from '../../preview/previews';
import { useConfigStore } from '../../stores/config';
import { useTaskStore } from '../../stores/tasks';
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
const event = (event_type: EventType, data: unknown, created_at = '2026-12-25T10:00:00Z'): TaskEvent => ({ id: ++id, task_id: 't1', event_type, data, created_at });
const PATCH = 'diff --git a/greeting.go b/greeting.go\n--- a/greeting.go\n+++ b/greeting.go\n@@ -1,2 +1,2 @@\n package main\n-old\n+new\n';

/** Shows the dialog as a page does, which keeps the tab. */
async function open<Call extends string>(over: Partial<TaskRecord> = {}, answers?: Answers<Call>, tab = '') {
  const task = aTask({ status: 'waiting', turns: 1, session_id: 's', ...over });
  const store = useTaskStore();
  store.put(task);
  const server = serve({
    'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/evidence': { requirements: [] }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/commits': [], 'GET /tasks/{id}/comments': { threads: [] },
    'GET /tasks/{id}/diff': { diff: '', behind_counts: {} }, 'GET /tasks/{id}/oversight': { status: 'pending' }, 'GET /tasks/{id}/pr': { repositories: [], offered: false }, 'GET /tasks/{id}/shipping': { ways: [] }, 'GET /tasks/{id}/review/transcript': { session_id: '', running: false, forks: [] },
    'GET /tasks/{id}/events': historyOf([]),
  }, answers);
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
    expect(says()).toContain('The remote rejected the push');
    expect(says()).toContain(stop.text);
    expect(document.querySelector('.landing pre')!.textContent).toBe(stop.detail);
  });

  it('names its branch once it is at the host, where git finds it', async () => {
    const branch_name = 'task/5b1c9a52';
    const pull = { id: 'P7', number: 7, url: '' };
    for (const [pulls, shown] of [[undefined, undefined], [{ '/srv/app': pull }, branch_name], [{ '/srv/app': { ...pull, merged: 'c1' } }, undefined]] as const) {
      document.body.replaceChildren();
      await open({ branch_name, pulls });
      expect(fact('Branch')).toBe(shown);
    }
  });

  it('commits the changes of the person that keep the work from being merged, and names them all', async () => {
    const uncommitted = [{ folder: '/code/tally', files: ['a.go', 'b.go', 'c.go', 'docs/d.md'] }];
    const stop = { problem: 'in_the_way' as const, text: 'main in tally cannot be updated because of your uncommitted changes in a.go, b.go, c.go and 1 more.', uncommitted };
    const { server } = await open({ landing: { accepted_at: '', stop } }, { 'POST /tasks/{id}/done': { status: 'ok' } });
    expect([...document.querySelectorAll('[aria-label="Files to commit"] li')].map((li) => li.textContent)).toEqual(uncommitted[0]!.files);
    await press('Commit these changes');
    expect(server.sent('POST /tasks/t1/done')).toEqual([{ commit_changes: true }]);
  });

  it('offers no commit when that is not enough', async () => {
    await open({ landing: { accepted_at: '', stop: { problem: 'in_the_way', text: 'main in tally cannot be updated because of an unfinished rebase, merge or bisect.' } } });
    expect(says()).not.toContain('Commit these changes');
  });

  it('shows the files that came with its prompt', async () => {
    await open({ files: [aKept('f1', 'server.log')] }, {}, 'overview');
    expect(document.querySelector('[aria-label="Attachments"] a')!.getAttribute('href')).toBe('/api/o/local/w/one/tasks/t1/files/server.log');
  });

  it('says which note it comes from, also when that was deleted', async () => {
    await open({ note_id: 'n1' }, { 'GET /notes/n1': { id: 'n1', name: 'Weekly planning' } });
    expect(fact('Created from')).toBe('Weekly planning');
    expect(control('Weekly planning').getAttribute('href')).toBe('/notes/n1');
    document.body.replaceChildren();
    await open({ note_id: 'n1' }, { 'GET /notes/n1': new Refusal(404, 'There is no such note.') });
    expect(fact('Created from')).toBe('Deleted note');
  });

  it('names the chat that it comes from, and opens it', async () => {
    const chats = { 'GET /agent/sessions': { threads: [aChat('a'), aChat('b', 'What to do next')], active_id: 'a', busy_thread_id: '' } };
    const { router } = await open({ from_chat: { chat: 'b', proposal: 'p' } }, chats);
    expect(fact('Created from')).toBe('What to do next');
    await press('What to do next');
    expect(router.currentRoute.value.path).toBe('/chat');
    expect(useChatStore().open).toBe('b');
  });

  it('says when the chat that it comes from was deleted', async () => {
    await open({ from_chat: { chat: 'c', proposal: 'p' } }, { 'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: '' } });
    expect(fact('Created from')).toBe('Deleted chat');
  });

  it('names the event at which it was started, and opens it', async () => {
    const { router } = await open({ from_event: { calendar: 'own', uid: 'e1', start: '2026-03-04T10:00:00Z', title: 'Planning' } });
    expect(fact('Created from')).toBe('Planning');
    await press('Planning');
    expect(router.currentRoute.value).toMatchObject({ path: '/schedule', query: { tab: 'week', event: 'e1', at: '2026-03-04T10:00:00Z' } });
  });

  it('links to the issue that it resolves, and to the error that it repairs', async () => {
    const url = 'https://github.com/acme/app/issues/12';
    openWorkspace('one', ['/srv/app'], { github: ['https://github.com/acme/app'] });
    await open({ about: { kind: 'issue', source: 'acme/app', id: '12', title: 'The wrong week', url, closes: true } });
    expect(fact('Issue')).toContain('Closes when merged into the default branch');
    expect(control('#12 The wrong week').getAttribute('href')).toBe(url);
    document.body.replaceChildren();
    await open({ about: { kind: 'error', source: 's1', id: '4107', title: 'week is undefined', url: 'https://sentry.example/4107' } });
    expect(fact('Fixes')).toBe('week is undefined');
  });

  it('says what became of an issue that the server closes', async () => {
    const about = { kind: 'issue' as const, tracker: 'linear' as const, source: 'ENG', id: 'ENG-7', title: 'The wrong week', url: 'https://linear.app/acme/issue/ENG-7/words', closes: true };
    const at = new Date().toISOString();
    await open({ status: 'done', about });
    expect(fact('Issue')).toMatch(/^ENG-7 The wrong week *Closes when merged into the default branch$/);
    document.body.replaceChildren();
    await open({ status: 'done', about, issue_outcome: { at } });
    expect(fact('Issue')).toMatch(/^ENG-7 The wrong week *Closed$/);
    document.body.replaceChildren();
    await open({ status: 'done', about, issue_outcome: { at, problem: 'Linear rejected the request.' } });
    expect(fact('Issue')).toMatch(/^ENG-7 The wrong week *Stays open\. Linear rejected the request\.$/);
  });

  it('settles there what keeps the work from landing', async () => {
    let questions: object[] = [{ folder: '/code/tally', branch: 'main', here: 1, remote: 2 }];
    const { server } = await open({ status: 'committing', targets: { '/code/tally': 'main' }, landing: { accepted_at: new Date().toISOString(), in: { '/code/tally': { place: 1, held: true } } } }, {
      'GET /git/line-questions': () => ({ questions }), 'POST /git/line-questions': () => { questions = []; return {}; },
    });
    expect(says()).toContain('Merge started just now');
    expect(actions()).toEqual(['Remove from queue']);
    expect(says()).toContain('Merging into main is paused: local and remote have diverged (1 local commit, 2 remote commits).');
    await press('Rebase local commits');
    expect(server.sent('POST /git/line-questions')).toEqual([{ folder: '/code/tally' }]);
    expect(says()).not.toContain('Merging into main is paused');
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

  it('opens on what fits its state, and changes the tab only for the person', async () => {
    await open({ status: 'in_progress' });
    expect(tabs()).toContain('*Activity');
    useTaskStore().put(aTask({ id: 't1', status: 'waiting', turns: 1 }));
    await settle();
    expect(tabs()).toContain('*Activity');
    document.body.replaceChildren();
    await open();
    expect(tabs()).toContain('*Overview');
    useTaskStore().put(aTask({ id: 't1', status: 'in_progress', turns: 1 }));
    await settle();
    expect(tabs()).toContain('*Overview');
    await press('Activity');
    expect(tabs()).toContain('*Activity');
  });

  it('runs the app while there is a working copy', async () => {
    const copy = { worktree_paths: { '/srv/app': '/copy' } };
    await open({ ...copy, status: 'in_progress' });
    expect(tabs()).toEqual(['Overview', '*Activity', 'Changes', 'Preview', 'Verification', 'History']);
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
    }, { 'GET /tasks/t1/events': historyOf(events) });
    expect(says()).not.toContain('An old answer');
    await press('Verification');
    expect(says()).not.toContain('An old report');
    await press('History');
    expect(says()).toContain('An old answer');
  });

  it('does not open the editor again for a task that has come back from the trash', async () => {
    await open({ status: 'backlog', turns: 0 }, { 'GET /api/flows': [] });
    await press('Edit');
    expect(says()).toContain('Edit task');
    const store = useTaskStore();
    store.remove('t1');
    await settle();
    store.put(aTask());
    await settle();
    expect(says()).not.toContain('Edit task');
  });

  it('says why the agent did not finish, and lets it go on', async () => {
    const { server } = await open({ failure_category: 'silent' }, { 'POST /tasks/t1/resume': { status: 'resumed' } });
    expect(says()).toContain('The agent did not respond');
    expect(actions()[0]).toBe('Resume');
    await press('Resume');
    expect(server.sent('POST /tasks/t1/resume')).toHaveLength(1);
  });

  it('calls the workflow, or the one agent, by its name', async () => {
    const answers = { 'GET /api/flows': [{ slug: 'crew-2', name: 'The crew', steps: [] }], 'GET /api/agents': [{ slug: 'scout', title: 'Pathfinder' }] };
    await open({ flow_id: 'crew-2' }, answers);
    expect(fact('Workflow')).toBe('The crew');
    useTaskStore().put(aTask({ flow_id: 'agent/scout' }));
    await settle();
    expect(fact('Agent')).toBe('Pathfinder');
  });

  it('draws the workflow with what its agents have done', async () => {
    const steps = [{ agent_slug: 'writer', agent_name: 'Writer' }, { agent_slug: 'checker', agent_name: 'Checker', back_to: 'writer' }];
    await open(
      { flow_id: 'crew-2', status: 'waiting', steps: [{ agent: 'writer', name: 'Writer', turn: 1, outcome: 'done' }, { agent: 'checker', name: 'Checker', turn: 2, outcome: 'not_passed' }] },
      { 'GET /api/flows': [{ slug: 'crew-2', name: 'The crew', steps }, { slug: 'implement', name: 'Implement', steps: [{ agent_slug: 'impl' }] }], 'GET /api/agents': [] },
    );
    const drawing = document.querySelector('[aria-label="Workflow"]')!;
    expect(drawing.textContent).toMatch(/Writer.*Done.*Checker.*Not passed/);
    // It is looked at here, and changed on its own page.
    expect(drawing.querySelector('button')).toBeNull();
    useTaskStore().put(aTask({ flow_id: 'implement', status: 'waiting', steps: [{ agent: 'impl', turn: 1, outcome: 'done' }] }));
    await settle();
    expect(document.querySelector('[aria-label="Workflow"]')).toBeNull();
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
    expect(tabs()[4]).toBe('*History');
  });

  it('says so when its history cannot be loaded', async () => {
    await open({}, { 'GET /tasks/t1/events': new Refusal(500, 'The file is damaged.') });
    expect(alerts()[0]).toContain('The history could not be loaded. The file is damaged.');
  });

  it('offers to take it out of the trash, and nothing else', async () => {
    const { server } = await open({ status: 'done', deleted_at: '2026-12-20T10:00:00Z', purge_at: '2026-12-27T10:00:00Z' }, { 'PATCH /tasks/t1': aTask({ status: 'done' }) });
    expect(says()).toMatch(/In the trash since Dec 20, .*, permanently deleted Dec 27/);
    expect(actions()).toEqual(['Restore']);
    await press('Restore');
    expect(server.sent('PATCH /tasks/t1')).toEqual([{ deleted: false }]);
  });
});

describe('the history', () => {
  afterEach(() => { vi.useRealTimers(); });

  it('is asked for from its last entry on while the agent works', async () => {
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] });
    const happened = [event('state_change', { from: 'backlog', to: 'in_progress', trigger: 'user' }), event('system', { result: 'Set up.' })];
    const { server } = await open({ status: 'in_progress' }, { 'GET /tasks/t1/events': historyOf(happened, 1) }, 'events');
    const asked = () => server.calls.filter((c) => c.call === 'GET /tasks/t1/events').map((c) => c.query.after);
    const [first, second] = happened.map((e) => String(e.id));
    expect(asked()).toEqual(['0', first]);
    expect(says()).toContain('Set up.');
    const times = () => server.calls.filter((c) => c.call === 'GET /tasks/t1/spans').length;
    const before = times();
    await vi.advanceTimersByTimeAsync(4000);
    await settle();
    expect(asked()).toEqual(['0', first, second]);
    expect(times()).toBe(before); // nothing has happened
    happened.push(event('system', { result: 'It looks around.' }));
    await vi.advanceTimersByTimeAsync(4000);
    await settle();
    expect(asked().at(-1)).toBe(second);
    expect(says()).toContain('Set up.');
    expect(says()).toContain('It looks around.');
    expect(times()).toBe(before + 1);
  });
});

describe('the steps of a long task', () => {
  const steps = (n: number) => Array.from({ length: n }, (_, i) => `${JSON.stringify({ kind: 'tool_start', tool: { name: `tool-${i}` } })}\n`).join('');
  const drawn = () => [...document.querySelectorAll('.step__label')].map((s) => s.textContent);
  /** The output of an agent that has ended. */
  const printed = async (output: string) => {
    await open({}, {}, 'activity');
    const stream = FakeStream.of('/tasks/t1/logs');
    stream.print(output);
    stream.end();
    await settle();
  };
  const inPortions = async () => {
    expect([drawn().length, drawn()[0], drawn().at(-1)]).toEqual([200, 'tool-250', 'tool-449']);
    await press('Show 200 earlier steps');
    expect([drawn().length, drawn()[0]]).toEqual([400, 'tool-50']);
    await press('Show 50 earlier steps');
    expect(drawn().length).toBe(450);
    expect(says()).not.toContain('earlier step');
  };

  it('are one line that opens in portions, the last ones first', async () => {
    await printed(steps(450));
    expect(says()).toContain('450 steps');
    expect(drawn()).toEqual([]);
    document.querySelector<HTMLDetailsElement>('.chain')!.open = true;
    await settle();
    await inPortions();
  });

  it('come in portions between the words of the agent, the last ones first', async () => {
    await printed(steps(450).replaceAll('\n', '\n{"kind":"error","text":"No."}\n'));
    expect(drawn()[0]).toBe('tool-350');
    await press('Show 200 earlier steps');
    expect(drawn()[0]).toBe('tool-250');
  });

  it('are looked through when one is searched, also those that are not on the page', async () => {
    await printed(steps(450));
    await fill(field('Filter steps'), 'tool-7');
    expect(drawn()).toEqual(['tool-7', ...Array.from({ length: 10 }, (_, i) => `tool-7${i}`)]);
  });
});

describe('the end of the steps', () => {
  const line = () => textsIn(document.querySelector('#open-task-panel')!);
  const going = { status: 'in_progress' } as const;
  const started = event('state_change', { from: 'backlog', to: 'in_progress' });
  const span = (is: 'span_start' | 'span_end') => event(is, { phase: 'worktree_setup', label: 'worktree_setup' });
  const print = async (...events: object[]) => {
    FakeStream.of('/tasks/t1/logs').print(events.map((e) => `${JSON.stringify(e)}\n`).join(''));
    await vi.waitFor(() => expect(document.querySelector('.steps, .work-line')).not.toBeNull());
    await new Promise((r) => { setTimeout(r, 160); });
    await settle();
  };

  it('says from the first moment what is done', async () => {
    await open(going, { 'GET /tasks/t1/events': historyOf([started, span('span_start')]) }, 'activity');
    expect(line()).toContain('Setting up the working copy');
  });

  it('says that the agent starts once its copy is there', async () => {
    await open(going, { 'GET /tasks/t1/events': historyOf([started, span('span_start'), span('span_end')]) }, 'activity');
    expect(line()).toContain('Starting the agent');
  });

  it('says that the agent starts again, and not how long ago it finished', async () => {
    const at = (time: string) => `2026-12-29T${time}Z`;
    const resumed = event('state_change', { from: 'waiting', to: 'in_progress', trigger: 'feedback' }, at('10:05:00'));
    await open(going, { 'GET /tasks/t1/events': historyOf([event('state_change', { from: 'backlog', to: 'in_progress' }, at('10:00:00')), resumed]) }, 'activity');
    await print({ kind: 'turn', turn: 1 }, { kind: 'tool_start', tool: { name: 'Bash' }, at: Date.parse(at('10:00:09')) }, { kind: 'result', text: 'Done.', at: Date.parse(at('10:01:00')) });
    expect(line()).toContain('Starting the agent');
    expect(line()).not.toContain('Finishing');
    await print({ kind: 'turn' }, { kind: 'system_init', at: Date.parse(at('10:05:02')) });
    expect(line()).toContain('Thinking');
  });

  it('has what began a turn at its place: the words of the person, and in a line what Wallfacer sent', async () => {
    const message = (id: string, turn: number, over: object) => event('message', { id, turn, from: { kind: 'person' }, text: '', ...over });
    await open(going, { 'GET /tasks/t1/events': historyOf([
      started, message('m1', 2, { text: 'Shorter, **please**' }), message('m2', 3, { from: { kind: 'wallfacer' }, about: 'test', text: 'It does not start.' }),
      message('m1', 4, { text: 'Shorter, **please**' }), message('m3', 5, { text: 'Merge it', files: [aKept('f1', 'wanted.png')] }),
    ]) }, 'activity');
    const does = (turn: number, command: string) => [{ kind: 'turn', turn }, { kind: 'tool_end', tool: { name: 'Bash', input: { command } } }];
    await print(...does(1, 'one'), ...does(2, 'two'), ...does(3, 'three'), ...does(4, 'four'));
    // The last one was given to the agent, which has done nothing about it yet.
    expect([...document.querySelectorAll('.steps > li')].map(wordsOf)).toEqual([
      expect.stringContaining('one'), 'Shorter, please', expect.stringContaining('two'), 'Test report sent to the agent', expect.stringContaining('three'), 'Turn 4', expect.stringContaining('four'),
      expect.stringMatching(/^Merge it.*wanted\.png/),
    ]);
    expect(document.querySelector('.is-message strong')?.textContent).toBe('please');
  });

  it('leads to a page that the agent made, from the step and from its words', async () => {
    const page = '/kept/one/pages/Release plan.html';
    const { router } = await open(going, {
      'GET /tasks/t1/events': historyOf([started]), 'GET /pages': { pages: [{ folder: '/kept/one/pages', path: 'Release plan.html', part: false, url: '', size: 1, modified: '' }] },
    }, 'activity');
    await print(
      { kind: 'tool_start', tool: { id: 'x', name: 'Write', input: { file_path: page, content: '<h1>Plan</h1>' } } }, { kind: 'tool_end', tool: { id: 'x' } },
      { kind: 'assistant', text: 'The plan is in `Release plan.html`.' }, { kind: 'tool_start', tool: { id: 'y', name: 'Bash', input: { command: 'ls' } } },
    );
    for (const link of document.querySelectorAll<HTMLElement>('.step__file, .steps a')) {
      await router.push('/board');
      link.click();
      await settle();
      expect(router.currentRoute.value.query).toEqual({ file: page });
    }
    expect([...document.querySelectorAll('.step__file, .steps a')].map((el) => el.textContent)).toEqual(['Release plan.html', 'Release plan.html']);
  });

  it('says what the agent does now, and what it has said stands above', async () => {
    await open(going, { 'GET /tasks/t1/events': historyOf([started]) }, 'activity');
    await print({ kind: 'assistant', text: 'I look first.' }, { kind: 'tool_start', tool: { id: 'x', name: 'Bash', input: { command: 'go test ./...', description: 'Run the tests' } } });
    expect(line()).toMatch(/I look first\..*Run the tests.*go test/);
    expect(document.querySelectorAll('.step')).toHaveLength(0);
    await print({ kind: 'tool_end', tool: { id: 'x', output: 'ok' } }, { kind: 'thinking', tokens: 249 });
    expect(document.querySelectorAll('.step')).toHaveLength(1);
    expect(line()).toMatch(/Thinking.*249 tokens/);
  });

  it.each([
    ['waiting', {}, 'Finished 12s'], ['done', {}, 'Finished 12s'], ['cancelled', {}, 'Cancelled 12s'],
    ['waiting', { failure_category: 'stopped' as const }, 'Stopped 12s'],
    ['failed', { failure_category: 'container_crash' as const }, 'Failed: The agent stopped unexpectedly 12s'],
  ] as const)('says how it ended: %s', async (status, over, words) => {
    await open({ status, ...over }, {}, 'activity');
    const output = FakeStream.of('/tasks/t1/logs');
    output.print([{ kind: 'system_init', at: 1000 }, { kind: 'tool_start', tool: { name: 'Bash' }, at: 5000 }, { kind: 'result', at: 13_400 }].map((e) => `${JSON.stringify(e)}\n`).join(''));
    output.end();
    await settle();
    expect(textsIn(document.querySelector('.work-end')!)).toBe(words);
  });
});

describe('what the agent said', () => {
  const answered = [event('output', { result: 'It greets **you**.', stop_reason: 'end_turn' })];

  it('stands above the field for the next message, which goes to the agent', async () => {
    const { server } = await open({}, { 'GET /tasks/t1/events': historyOf(answered), 'POST /tasks/t1/feedback': { status: 'ok' } });
    expect(document.querySelector('.overview__answer strong')?.textContent).toBe('you');
    expect((control('Send') as HTMLButtonElement).disabled).toBe(true);
    await fill(document.querySelector('[aria-label="Message to the agent"]')!, 'Shorter, please');
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Shorter, please' }]);
  });

  it('is not said twice when it is the error', async () => {
    const error = 'API Error: overloaded';
    await open({ status: 'failed', failure_category: 'agent_error' }, {
      'GET /tasks/t1/events': historyOf([event('output', { result: error }), event('error', { error })]),
    });
    expect(says()).toContain('The agent reported an error');
    expect(says().split(error)).toHaveLength(2);
  });

  it('shows what the program of the agent has printed when it broke down', async () => {
    await open({ status: 'failed', failure_category: 'container_crash' }, {
      'GET /tasks/t1/events': historyOf([event('error', { error: 'The agent exited with code 3.', detail: 'segfault' })]),
    });
    expect(document.querySelector('.overview__problem')!.textContent).toBe('The agent stopped unexpectedlyThe agent exited with code 3.\n\nsegfault');
  });
});

describe('messages to the agent', () => {
  const box = () => document.querySelector<HTMLElement>('[aria-label="Message to the agent"]')!;
  const unread = () => document.querySelector('[aria-label="Queued messages"]')?.textContent?.replace(/\s+/g, ' ') ?? '';
  const working = { status: 'in_progress', turns: 2 } as const;

  it('are sent while it works, and shown until it reads them', async () => {
    const { server } = await open(working, { 'POST /tasks/t1/feedback': { status: 'waits' } }, 'overview');
    await fill(box(), 'Use port 80');
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Use port 80' }]);
    expect(textIn(box())).toBe('');
    useTaskStore().put(aTask({ ...working, inbox: [toTask('m0', 'Read already', { turn: 2 }), toTask('m1', 'Use port 80', { comments: [{ no: 1, thread: 'c1' }] })] }));
    await settle();
    expect(unread()).toContain('Sent after this turn.');
    expect(unread()).toContain('With 1 comment');
    expect(unread()).toContain('Use port 80');
    expect(unread()).not.toContain('Read already');
    useTaskStore().put(aTask({ ...working, turns: 3, inbox: [toTask('m1', 'Use port 80', { turn: 3 })] }));
    await settle();
    expect(unread()).toBe('');
  });

  it('are written in one field, which is on every tab with what is in it', async () => {
    await open({ worktree_paths: { '/srv/app': '/copy' } }, { 'GET /previews/proposals': { programs: [] }, 'GET /tasks/{id}/review/transcript': new Refusal(404, 'Nobody has reviewed it.') });
    await fill(box(), 'Half a sentence');
    for (const tab of ['Overview', 'Activity', 'Changes', 'Preview', 'Verification', 'History']) {
      await press(tab);
      expect(tabs()).toContain(`*${tab}`);
      expect([...document.querySelectorAll('[aria-label="Message to the agent"]')].map(textIn)).toEqual(['Half a sentence']);
    }
  });

  it('have a field of one line until somebody uses it', async () => {
    await open({}, { 'GET /tasks/t1/events': historyOf([event('output', { result: 'It greets.' })]) });
    const tools = () => !!document.querySelector('.reply [aria-label="Formatting"]');
    const use = async () => { box().focus(); await settle(); };
    expect(tools()).toBe(false);
    await use();
    expect(tools()).toBe(true);
    box().blur(); // that alone moves nothing under the pointer
    await settle();
    expect(tools()).toBe(true);
    await press('Raw');
    expect(tools()).toBe(false);
    await use();
    expect(tools()).toBe(true);
    await press('Changes');
    expect(tools()).toBe(false);
    await fill(box(), 'Shorter');
    await press('Overview');
    expect(tools()).toBe(true);
  });

  it('take what others say, beside what is written already', async () => {
    const said: Remark = { id: 'r1', person: 'bo', name: 'Bo', text: 'Does it read tabs?\n\nI think it has to.', sent: '2026-12-25T10:00:00Z' };
    const { server } = await open({ ...working, remarks: [said] }, {}, 'overview');
    await fill(box(), 'Look at this:');
    await press('Quote to agent');
    expect(textIn(box())).toBe('Look at this:\n\nBo writes about this task:\n\n> Does it read tabs?\n>\n> I think it has to.');
    expect(box().contains(document.activeElement)).toBe(true);
    // The person sends it, or not.
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([]);
  });

  it('have a field also before the task begins, once there is something to pass on', async () => {
    await open({ status: 'backlog', turns: 0, remarks: [{ id: 'r1', person: 'bo', name: 'Bo', text: 'Not before Friday', sent: '2026-12-25T10:00:00Z' }] });
    expect(box()).toBeNull();
    await press('Quote to agent');
    expect(textIn(box())).toContain('> Not before Friday');
    expect(box().contains(document.activeElement)).toBe(true);
  });

  it('take what the app prints', async () => {
    openWorkspace('one', ['/srv/app'], { workspace: { ...aWorkspace('one', ['/srv/app']).workspace, programs: [{ name: 'web', folder: '/srv/app', within: '', prepare: '', start: 'make dev', variables: '' }] } });
    usePreviews().all = [{ of: 't1', started_at: '2026-12-25T10:00:00Z', programs: [{ name: 'web', phase: 'ended', end: 'itself', code: 2, framed: false }] }];
    await open({ worktree_paths: { '/srv/app': '/copy' } }, {}, 'preview');
    FakeStream.of('/previews/').print('Error: no such module\n');
    await vi.waitFor(() => expect(says()).toContain('no such module'));
    await press('Add to message');
    expect(textIn(box())).toContain('Error: no such module');
    expect(box().contains(document.activeElement)).toBe(true);
  });

  it('can begin with a ready text', async () => {
    await open(working, {}, 'overview');
    await fill(box(), '/und');
    await key(box(), 'Tab');
    expect(textIn(box())).toBe('Undo everything that the task did not ask for, and list it. ');
  });

  it('can be changed and cancelled until then', async () => {
    const at = 'DELETE /tasks/t1/messages';
    const { server } = await open({ ...working, inbox: [toTask('m1', 'Use port 80')] }, {
      [`${at}/m1`]: { status: 'ok' }, [`${at}/m2`]: new Refusal(409, 'This message was already sent or deleted.', 'task_message_gone'),
    }, 'overview');
    await fill(box(), 'And log it');
    await press('Edit message');
    expect(server.calls.filter((c) => c.call === `${at}/m1`)).toHaveLength(1);
    expect(textIn(box())).toBe('Use port 80\n\nAnd log it');
    useTaskStore().put(aTask({ ...working, inbox: [toTask('m2', 'Too late')] }));
    await settle();
    await press('Remove message');
    expect(useToastStore().toasts.map((t) => t.message).join()).toContain('The message was not removed. This message was already sent');
    expect(textIn(box())).not.toContain('Too late');
  });

  it('can be a file alone, which is in the field again when the message is changed', async () => {
    const { server } = await open(working, { ...keeping(), 'POST /tasks/t1/feedback': { status: 'waits' }, 'DELETE /tasks/t1/messages/m1': { status: 'ok' } }, 'overview');
    await drop(box(), { files: [aFile('wanted.png', 'x', 'image/png')] });
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: '', files: ['f1'] }]);
    expect(listed('Files to attach')).toEqual([]);
    useTaskStore().put(aTask({ ...working, inbox: [toTask('m1', '', { files: [aKept('f1', 'wanted-2.png', 'image/png')] })] }));
    await settle();
    expect(document.querySelector('[aria-label="Attachments"] a')!.getAttribute('href')).toBe('/api/o/local/w/one/tasks/t1/files/wanted-2.png');
    await press('Edit message');
    expect(listed('Files to attach')).toEqual(['wanted-2.png']);
    pinia = stores(); // the page is loaded again
    expect(useReplyStore().of('t1').files.map((f) => f.id)).toEqual(['f1']);
  });

  it('can stop the turn, so that they are read now', async () => {
    const { server } = await open({ ...working, inbox: [toTask('m1', 'Stop that')] }, { 'POST /tasks/t1/stop': { status: 'stopping' } }, 'overview');
    await press('Send now');
    expect(server.calls.filter((c) => c.call === 'POST /tasks/t1/stop')).toHaveLength(1);
    expect((control('Stopping…') as HTMLButtonElement).disabled).toBe(true);
  });

  it('wait for the person once they have stopped the agent, and that is no fault of the task', async () => {
    const { server } = await open({ ...working, inbox: [toTask('m1', 'Use port 80')] }, { 'POST /tasks/t1/stop': { status: 'stopping' } }, 'overview');
    await press('Stop');
    expect(server.sent('POST /tasks/t1/stop')).toEqual([{ wait: true }]);
    useTaskStore().put(aTask({ ...working, failure_category: 'stopped', inbox: [toTask('m1', 'Use port 80')] }));
    await settle();
    expect(says()).toContain('Stopping');
    expect(unread()).toContain('Sent with your next message.');
    for (const name of ['Stop', 'Send now']) expect(() => control(name)).toThrow();
    useTaskStore().put(aTask({ status: 'waiting', session_id: 's', failure_category: 'stopped' }));
    await settle();
    expect(document.querySelector('.open-task__notes')!.textContent).toContain('Stopped');
    expect(document.querySelector('.overview__problem')).toBeNull();
    expect(control('Resume')).toBeTruthy();
  });

  it('of Wallfacer itself are shown with its name, and stay', async () => {
    await open({ inbox: [toTask('m1', 'The greeting is missing', { from: { kind: 'wallfacer' }, about: 'test' })] });
    expect(unread()).toContain('Sent with your next message.');
    expect(unread()).toContain('From Wallfacer');
    expect(() => control('Edit message')).toThrow();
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
  const unread = () => document.querySelector('[aria-label="Queued messages"]')?.textContent?.replace(/\s+/g, ' ') ?? '';
  const link = (name: string) => [...document.querySelectorAll('a')].find((a) => a.textContent === name)?.getAttribute('href');
  const question = toTask('m1', 'Is it Find now?', { from: { kind: 'task', task: 't2', name: 'Use the store' }, asks: true, aside: true });

  it('are shown with a link to the task, until there is room', async () => {
    await open({ inbox: [question] }, {}, 'overview');
    expect(unread()).toContain('Sent when another task ends.');
    expect(unread()).toContain('Question from Use the store');
    expect(link('Use the store')).toBe('/board?task=t2');
    expect(() => control('Remove message')).toThrow();
  });

  it('wait for the person after some turns', async () => {
    await open({ inbox: [question], alone: 5 }, {}, 'overview');
    expect(unread()).toContain('Paused after 5 turns. Sent with your next message.');
    expect(says()).toContain('Paused after 5 turns1 unread message');
  });

  it('say whom the task waits for', async () => {
    await open({ asked: [{ id: 'm2', task: 't3', name: 'Rename the store', asked: '' }] }, {}, 'overview');
    expect(says()).toContain('Waiting for an answer from “Rename the store”');
    expect(document.querySelector('.side__rest ul')?.textContent?.replace(/\s+/g, ' ')).toContain('Rename the storeNo answer yet');
  });

  it('are in the history, with what the agent wrote itself', async () => {
    const at = { kind: 'task', task: 't3', name: 'Rename the store' };
    await open({}, { 'GET /tasks/t1/events': historyOf([
      event('letter', { id: 'm2', to: at, asks: true, text: 'Is it Find now?' }), event('letter', { id: 'm2', to: at, asks: true, text: 'Is it Find now?' }),
      event('message', { id: 'm3', from: at, answers: 'm2', text: 'It is.' }), event('letter', { id: 'm4', to: { kind: 'task', task: 't4567890a' }, text: 'Thanks' }),
      event('message', { id: 'm5', from: { kind: 'wallfacer' }, text: 'It was cancelled.' }),
    ]) }, 'events');
    const said = [...document.querySelectorAll('.history li:not(.history__day) > div')].map((d) => d.textContent!.replace(/\s+/g, ' ').trim());
    expect(said).toEqual([
      'Message from WallfacerIt was cancelled.', 'Message to Task t4567890Thanks', 'Answer from Rename the storeIt is.', 'Question to Rename the storeIs it Find now?',
    ]);
    expect(link('Rename the store')).toBe('/board?task=t3');
  });
});

describe('a task that goes on after its work has landed', () => {
  const merges = [{ at: '2026-12-24T10:00:00Z', commits: { '/srv/app': 'abcdef1234' } }, { at: '2026-12-25T10:00:00Z', commits: { '/srv/app': '1234567890' } }];

  it('lists each time, and tells old changes from new ones', async () => {
    await open({ status: 'waiting', merges: merges.slice(0, 1) }, { 'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} } }, 'changes');
    expect(says()).toContain('Changes since last merge');
    expect(fact('Merged')).toMatch(/^Dec 24/);
    useTaskStore().put(aTask({ status: 'done', merges }));
    await settle();
    expect(document.querySelectorAll('dd [title^="app: "]')).toHaveLength(2);
  });

  it('says nothing more of a task that has landed once', async () => {
    await open({ status: 'done', merges: merges.slice(0, 1) }, { 'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} } }, 'changes');
    expect(says()).toContain('Changed files');
    expect(fact('Merged')).toBeUndefined();
  });
});

describe('the changes', () => {
  const changed = (...threads: CommentThread[]) => ({
    'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} }, 'POST /tasks/t1/feedback': { status: 'ok' }, ...commentsOnTask(threads),
  });
  const cards = () => [...document.querySelectorAll('.comment')].map(textsIn);

  it('take comments on lines, which go with the message and lead back to their line', async () => {
    const { server } = await open({}, changed(), 'changes');
    await press('Comment on line 2', document.querySelector('.diff-line.is-add')!);
    await fill(field('Comment on line 2'), 'Not this word');
    await press('Comment', document.querySelector('.diff-below')!);
    expect(cards()).toEqual(['You just now Not sent Not this word']);
    await press('Overview');
    await press(/^greeting.go:2/);
    expect(tabs()[2]).toBe('*Changes');
    expect(document.querySelector('.diff-line.is-target')!.textContent).toContain('new');
    await press('Send with 1 comment');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: '', comments: ['c1'] }]);
  });

  it('do not make the field larger under the hands of whoever writes a comment', async () => {
    await open({}, changed(), 'changes');
    const list = () => document.querySelector('[aria-label="Attached comments"]');
    await press('Comment on line 2', document.querySelector('.diff-line.is-add')!);
    await fill(field('Comment on line 2'), 'Not this word');
    expect(says()).toContain('Send with 1 comment');
    expect(list()).toBeNull();
    await press('Comment', document.querySelector('.diff-below')!);
    expect(list()?.textContent).toContain('Not this word');
  });

  it('show each comment below its line, with what the agent says and how far it is', async () => {
    const { server } = await open({}, changed(
      aThread('c1', 'answered', { said: [said('a', 'Why?'), said('b', 'It is shorter.', { agent: true })] }),
      aThread('c2', 'given', { said: [said('d', 'And this?')], removed: true }),
      aThread('c3', 'resolved'),
    ), 'changes');
    expect([...document.querySelectorAll('.diff-below')].map((el) => [el.previousElementSibling!.className.match(/is-\w+/)![0], textsIn(el)])).toEqual([
      ['is-del', 'You just now Sent And this? Reply Resolve'],
      ['is-add', 'You just now Why? Agent just now It is shorter. Reply Resolve Words of c3 Resolved'],
    ]);
    const [, first] = document.querySelectorAll('.comment');
    await press('Reply', first);
    await fill(field('Reply'), 'Shorter is not clearer.');
    await press('Reply', first);
    expect(cards()[1]).toBe('You just now Why? Agent just now It is shorter. You just now Not sent Shorter is not clearer.');
    expect(says()).toContain('Send with 1 comment');
    await press('Resolve', document.querySelector('.comment')!);
    expect(cards()[0]).toBe('And this? Resolved');
    expect(server.sent('PATCH /tasks/t1/comments/c2')).toEqual([{ resolved: true }]);
    await press(/Resolved$/);
    await press('Reopen');
    expect(cards()[0]).toContain('Reply Resolve');
  });

  it('let a comment be changed until the agent has it', async () => {
    await open({}, changed(aThread('c1', 'open'), aThread('c2', 'given')), 'changes');
    expect(document.querySelectorAll('[aria-label="Edit comment"]')).toHaveLength(1);
    await press('Edit comment');
    expect(textIn(field('Comment'))).toBe('Words of c1');
    await fill(field('Comment'), 'Other words');
    await press('Save');
    expect(cards()[0]).toContain('Other words');
    await press('Edit comment');
    await press('Remove');
    expect(cards()).toHaveLength(1);
  });

  it('list comments whose lines are gone, also one that is still being written', async () => {
    useReplyStore().comment('t1', { at: 'x', repository: '', path: 'b.go', line: 7, removed: false, code: 'b := 2', text: 'Name it' });
    const { server } = await open({}, changed(
      aThread('c1', 'answered', { from: 0, to: 0, lines: 'old line' }), aThread('c2', 'resolved', { from: 0, to: 0 }),
    ), 'changes');
    const gone = () => [...document.querySelectorAll('[aria-label="Comments on removed lines"] > li')].map(textsIn);
    expect(gone()).toEqual([expect.stringMatching(/^greeting.go old line You just now Words of c1/), expect.stringMatching(/^b.go b := 2 .*Cancel Comment$/)]);
    await press('Show 1 resolved comment on removed lines');
    expect(gone()).toHaveLength(3);
    await press('Send with 1 comment');
    expect(server.sent('POST /tasks/t1/comments')).toEqual([{ folder: '', path: 'b.go', removed: false, from: 7, to: 7, lines: 'b := 2', text: 'Name it' }]);
  });

  it('say when the comments could not be loaded', async () => {
    await open({}, { ...changed(), 'GET /tasks/t1/comments': new Refusal(500, 'The file is damaged.') }, 'overview');
    expect(alerts()).toEqual(['The comments could not be loaded. The file is damaged. Try again']);
  });

  it('keep the words when a comment was not saved', async () => {
    await open({}, { ...changed(), 'POST /tasks/t1/comments': new Refusal(500, 'The disk is full.') }, 'changes');
    await press('Comment on line 1');
    await fill(field('Comment on line 1'), 'Why?');
    await press('Comment', document.querySelector('.diff-below')!);
    expect(alerts()).toEqual(['The comment was not saved. The disk is full.']);
    expect(textIn(field('Comment on line 1'))).toBe('Why?');
    await fill(field('Comment on line 1'), '');
    await press('Cancel');
    expect(document.querySelector('.diff-below')).toBeNull();
  });

  it('take none when nobody would read them', async () => {
    await open({ status: 'cancelled' }, { 'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} } }, 'changes');
    expect(says()).toContain('greeting.go');
    expect(document.querySelector('.diff-line__add')).toBeNull();
  });
});

describe('the verification', () => {
  it('begins with what its agent shows', async () => {
    await open({}, { 'GET /tasks/{id}/evidence': { requirements: [{ says: 'It greets', by: 'none' }] } }, 'verification');
    expect([...document.querySelectorAll('h3')].slice(0, 3).map(wordsOf)).toEqual(['Requirements', 'Test', 'Review']);
    expect(says()).toContain('It greets');
  });

  it('shows what the test found', async () => {
    await open({ last_test_result: 'fail', criteria: 'It greets' }, {
      'GET /tasks/t1/events': historyOf([
        event('span_start', { phase: 'agent_turn', label: 'implementation_1' }), event('output', { result: 'The work' }),
        event('span_start', { phase: 'agent_turn', label: 'test_2' }), event('output', { result: 'It does not greet' }),
      ]),
    }, 'verification');
    expect(says()).toContain('Failed');
    expect(document.querySelector('.verification__report')!.textContent).toContain('It does not greet');
    expect(document.querySelector('.verification__report')!.textContent).not.toContain('The work');
    expect(says()).toContain('Not reviewed');
  });

  it('shows how a review ended, and what was said in it', async () => {
    await open({ review_outcome: 'attacks', review_unresolved: 1, review_headline: 'An empty name is not handled' }, {
      'GET /tasks/t1/review/transcript': {
        session_id: 'r', running: false, config: { forks: 1, max_rounds: 3, cost_cap: 0, author: 'openai', critics: ['openai'] },
        outcome: { termination: 'max-turn', total_attacks: 2, by_status: {}, wall_seconds: 90, tokens: 1200 },
        forks: [{ index: 0, rounds: [{ round: 1, role: 'critic', body: 'What about no name?', ts: '2026-12-25T10:00:00Z' }] }],
      },
    }, 'verification');
    expect(says()).toContain('1 problem');
    expect(says()).toContain('An empty name is not handled');
    expect(says()).toContain('2 problems raised');
    expect(document.querySelector('[title="Critics: OpenAI. Author: OpenAI."]')).toBeTruthy();
    expect(says()).toContain('What about no name?');
  });
});

describe('beside the task', () => {
  it('stand the tasks that take its work back, and whose work it takes back', async () => {
    const other = useTaskStore();
    other.put(aTask({ id: 't2', title: 'Revert “Greeting”', status: 'committing', takes_back: 't1' }));
    await open({ status: 'done', takes_back: 't0' }, { 'GET /tasks/t0': aTask({ id: 't0', title: 'Hello', status: 'done' }) });
    const list = (title: string) => wordsOf([...document.querySelectorAll('h3')].find((h) => h.textContent === title)!.closest('section')!);
    expect(list('Reverted by')).toBe('Reverted byMergingRevert “Greeting”');
    expect(list('Reverts')).toBe('RevertsDoneHello');
  });

  it('stand its facts', async () => {
    await open({
      model_override: 'claude-opus-4-6', branch_name: 'task/1', worktree_paths: { '/home/me/greeting': '/w' }, tags: ['priority:high'],
      usage: { input_tokens: 1000, output_tokens: 2000, cache_read_input_tokens: 9000, cache_creation_input_tokens: 0, cost_usd: 1.5 },
    });
    expect(fact('Model')).toBe('Opus 4.6');
    expect(fact('Tokens')).toMatch(/^10k input, 9k cached\s*2k output$/);
    expect(fact('Cost')).toBe('$1.50');
    expect(fact('Budget')).toBeUndefined();
    expect(fact('Tags')).toBe('high');
    expect(says()).not.toContain('Pull request');
  });
});

describe('the budget of a task', () => {
  const usage = { input_tokens: 100_000, output_tokens: 1, cache_read_input_tokens: 800_000, cache_creation_input_tokens: 300_000, cost_usd: 3.1 };
  const parts = () => [...document.querySelectorAll('dd > .side__line')].filter((p) => / of /.test(p.textContent!)).map((p) => `${p.classList.contains('side__over') ? 'over: ' : ''}${p.textContent}`);

  it('stands beside what is used, in the place of the time and the cost', async () => {
    await open({ budget: { minutes: 45, cost_usd: 5 }, worked_ms: 31 * 60_000, usage });
    expect(parts()).toEqual(['31 of 45 min', '$3.10 of $5.00']);
    expect([fact('Cost'), fact('Duration')]).toEqual([undefined, undefined]);
  });

  it('is marked where it is used up, and asks nothing', async () => {
    await open({ budget: { minutes: 30, cost_usd: 5, tokens: 1_000_000 }, worked_ms: 31 * 60_000, usage });
    expect(parts()).toEqual(['over: 31 of 30 min', '$3.10 of $5.00', 'over: 1.2M of 1M tokens']);
    expect(document.querySelector('.overview__problem')).toBeNull();
    expect(actions()[0]).toBe('Merge');
  });
});

describe('the history', () => {
  it('is told day by day, the latest first, with earlier attempts', async () => {
    const now = new Date();
    await open({ retry_history: [{ retired_at: now.toISOString(), prompt: 'P', status: 'failed', result: 'Half of it', turns: 2, cost_usd: 0.5, failure_category: 'timeout' }] }, {
      'GET /tasks/t1/events': historyOf([
        event('state_change', { from: '', to: 'backlog', trigger: 'user' }, `${now.getFullYear()}-12-01T10:00:00Z`),
        event('message', { id: 'm1', from: { kind: 'person' }, text: 'Shorter' }, `${now.getFullYear()}-12-03T10:00:00Z`),
      ]),
    }, 'events');
    expect([...document.querySelectorAll('.history__day')].map((d) => d.textContent)).toEqual(['Dec 3', 'Dec 1']);
    expect([...document.querySelectorAll('.history li:not(.history__day) > div')].map((d) => d.textContent!.trim())).toEqual(['Message to the agentShorter', 'Created']);
    expect(says()).toMatch(/Attempt 1 ?Failed: .* ?2 turns · \$0.50/);
  });
});

describe('a message in the history', () => {
  it('has its files, also when there are two without a text', async () => {
    const message = (id: string, name: string) => event('message', { id, from: { kind: 'person' }, text: '', files: [aKept(id, name)] });
    await open({}, { 'GET /tasks/t1/events': historyOf([message('m1', 'a.txt'), message('m2', 'b.txt')]) }, 'events');
    expect(listed('Attachments')).toEqual(['b.txt', 'a.txt']);
  });
});

describe('the timeline', () => {
  it('shows each step once, with what it cost', async () => {
    const span = (phase: string, label: string, from: number, to: number) => ({ phase, label, started_at: new Date(from).toISOString(), ended_at: new Date(to).toISOString(), duration_ms: to - from });
    await open({ status: 'done' }, {
      'GET /tasks/t1/spans': { spans: [span('agent_turn', 'implementation_1', 1000, 61_000), span('commit', 'cleanup', 70_000, 71_000), span('worktree_cleanup', 'worktree_cleanup', 70_000, 71_000)] },
      'GET /tasks/t1/turn-usage': [{ turn: 1, timestamp: new Date(61_000).toISOString(), cost_usd: 0.42, sub_agent: 'implementation' }],
    }, 'events');
    expect([...document.querySelectorAll('.timeline li')].map((li) => [...li.querySelectorAll('span')].map((s) => s.textContent!.trim()).filter(Boolean))).toEqual([['Turn 1', '1m', '$0.42'], ['Remove the working copy', '1s']]);
    expect(fact('Duration')).toBe('1m 1s');
  });
});
