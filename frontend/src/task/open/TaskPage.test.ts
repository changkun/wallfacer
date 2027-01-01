import { beforeEach, describe, expect, it, vi } from 'vitest';
import { defineComponent, h, ref } from 'vue';
import { alerts, aWorkspace, control, FakeStream, field, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, textIn, textsIn, windowIs, wordsOf, type Answers } from '../../../tests/page';
import { aChat } from '../../../tests/chat';
import { aThread, commentsOnTask, forLater, said } from '../../../tests/comments';
import { atFoot, fieldAtFoot, withFoot } from '../../../tests/foot';
import { aFile, aKept, drop, keeping, listed } from '../../../tests/files';
import { settingsWith } from '../../../tests/models';
import { SEARCH, withProjects } from '../../../tests/projects';
import { aTask, historyOf, toTask } from '../../../tests/task';
import type { TaskEvent, TaskRecord } from '../../api/types';
import type { CommentThread, EventType, HookRun, PullReview, Remark, ReviewComment } from '../../api/types.gen';
import { useChatPrefs } from '../../chat/prefs';
import { usePreviews } from '../../preview/previews';
import { useConfigStore } from '../../stores/config';
import { useTaskStore } from '../../stores/tasks';
import PageBar from '../../ui/PageBar.vue';
import { useToastStore } from '../../ui/toast';
import TaskDialogs from '../TaskDialogs.vue';
import { useReplyStore } from './reply';
import TaskPage from './TaskPage.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = settingsWith();
});

const says = () => document.body.textContent!.replace(/\s+/g, ' ');
const tabs = () => [...document.querySelectorAll('[role="tab"]')].map((t) => `${t.getAttribute('aria-selected') === 'true' ? '*' : ''}${t.textContent!.trim()}`);
/** The buttons for the task: the frequent ones, and at the end the main one, if it has one. */
const actions = () => [...document.querySelectorAll('[aria-label="Actions"] button:not(.icon-btn)')].map(textsIn);
const main = () => textsIn(document.querySelector('.actions__main') ?? document.createElement('p'));
/** What stands in the line below the name, after the state. */
const facts = () => [...document.querySelectorAll('[aria-label="Facts"] > li')].map(textsIn);
const fact = (name: string) => [...document.querySelectorAll('dt')].find((d) => d.textContent === name)?.nextElementSibling?.textContent?.replace(/\s+/g, ' ').trim();

let id = 0;
const event = (event_type: EventType, data: unknown, created_at = '2026-12-25T10:00:00Z'): TaskEvent => ({ id: ++id, task_id: 't1', event_type, data, created_at });
const PATCH = 'diff --git a/greeting.go b/greeting.go\n--- a/greeting.go\n+++ b/greeting.go\n@@ -1,2 +1,2 @@\n package main\n-old\n+new\n';

/** Shows the task in the frame of the console, with the bar over it. Whoever opens it keeps the tab. */
async function open<Call extends string>(over: Partial<TaskRecord> = {}, answers?: Answers<Call>, tab = '') {
  const task = aTask({ status: 'waiting', turns: 1, session_id: 's', ...over });
  const store = useTaskStore();
  store.put(task);
  const server = serve({
    'GET /tasks/{id}/spans': { spans: [] }, 'GET /tasks/{id}/evidence': { requirements: [] }, 'GET /tasks/{id}/turn-usage': [], 'GET /tasks/{id}/commits': [], 'GET /tasks/{id}/comments': { threads: [] },
    'GET /tasks/{id}/diff': { diff: '', behind_counts: {} }, 'GET /tasks/{id}/oversight': { status: 'pending' }, 'GET /tasks/{id}/pr': { repositories: [], offered: false }, 'GET /tasks/{id}/shipping': { ways: [] },
    'GET /tasks/{id}/events': historyOf([]),
  }, answers);
  const close = vi.fn();
  const { router } = await show(withFoot(defineComponent(() => {
    const shown = ref(tab);
    return () => [
      h(PageBar),
      h(TaskPage, { task: (store.find(task.id) ?? task) as TaskRecord, tab: shown.value, 'onUpdate:tab': (t: string) => { shown.value = t; }, onLeave: close }),
      h(TaskDialogs),
    ];
  })), { pinia });
  return { server, close, task, router };
}

describe('the open task', () => {
  it('says why the work did not land, with the words of git', async () => {
    const stop = { problem: 'refused' as const, text: 'The remote of tally does not take the push to main.', detail: 'remote: main is protected' };
    await open({ landing: { accepted_at: '', stop } });
    expect(says()).toContain('Push rejected');
    expect(says()).toContain(stop.text);
    expect(says()).toContain(stop.detail);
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

  it('has below its name since when it has its state, whatever else was changed since', async () => {
    const hour = 3600_000;
    const past = (hours: number) => new Date(Date.now() - hours * hour - 30_000).toISOString();
    const below = async (over: Partial<TaskRecord>, from: string) => {
      document.body.replaceChildren();
      const moved = { ...event('state_change', { from, to: over.status }), created_at: past(3) };
      await open({ created_at: past(9), updated_at: past(1), ...over }, { 'GET /tasks/t1/events': historyOf([moved]) });
      return textsIn(document.querySelector('.open-task__line')!).replace(/ Claude$/, '');
    };
    expect(await below({ status: 'waiting' }, 'in_progress')).toBe('Waiting for 3h');
    expect(await below({ status: 'in_progress' }, 'waiting')).toBe('Running for 3h');
    expect(await below({ status: 'done' }, 'committing')).toBe('Done 3h ago');
    expect(await below({ status: 'done', archived: true }, 'committing')).toBe('Done 3h ago Archived');
    expect(await below({ status: 'backlog', turns: 0 }, '')).toBe('Backlog Created 9h ago');
  });

  it('has the pull requests of its work beside its state, also once they are merged', async () => {
    const ref = (number: number, merged = '') => ({ id: `P${number}`, number, url: `https://github.example/pull/${number}`, ...(merged && { merged }) });
    const links = () => [...document.querySelectorAll('.open-task__line .pull-link')].map((a) => [a.textContent!.trim(), a.getAttribute('href'), a.getAttribute('aria-label'), a.getAttribute('target'), a.getAttribute('rel')]);
    const link = (number: number) => [`#${number}`, `https://github.example/pull/${number}`, `Pull request #${number} on GitHub`, '_blank', 'noopener'];
    await open({ pulls: { '/srv/web': ref(9), '/srv/app': ref(7) } });
    expect(links()).toEqual([link(7), link(9)]);
    document.body.replaceChildren();
    await open({ status: 'done', commit_hashes: { '/srv/app': 'c1' }, merges: [{ at: '2026-12-25T10:00:00Z', commits: { '/srv/app': 'c1' }, pulls: { '/srv/app': ref(7, 'c1') } }] });
    expect(links()).toEqual([link(7)]);
    document.body.replaceChildren();
    await open({ status: 'done', commit_hashes: { '/srv/app': 'c1' }, merges: [{ at: '2026-12-25T10:00:00Z', commits: { '/srv/app': 'c1' } }] });
    expect(links()).toEqual([]);
  });

  it('has its name in the bar once the heading has gone beneath that', async () => {
    await open();
    const page = document.querySelector<HTMLElement>('.open-task__page')!;
    const inBar = () => document.querySelector('.topbar__open')?.textContent;
    Object.defineProperty(document.querySelector('h1')!, 'offsetHeight', { value: 26 });
    const scrollTo = async (top: number) => { page.scrollTop = top; page.dispatchEvent(new Event('scroll')); await settle(); };
    await scrollTo(20);
    expect(inBar()).toBeUndefined();
    await scrollTo(40);
    expect(inBar()).toBe(document.querySelector('h1')!.textContent);
  });

  it('says below its name that it starts next', async () => {
    await open({ status: 'backlog', turns: 0, queued_at: '2026-12-25T11:00:00Z' });
    expect(textsIn(document.querySelector('.open-task__notes')!)).toBe('Starts next');
  });

  it('has what helps to decide in one line below its name, and everything else one press away', async () => {
    await open({ model_override: 'claude', usage: { input_tokens: 10, output_tokens: 5, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 0.4 }, tags: ['ui'], from_chat: { chat: 'c', proposal: 'p' }, branch_name: 'task/1', pulls: { '/srv/app': { id: 'P7', number: 7, url: '' } } });
    expect(facts()).toEqual(['Claude', '#7', '$0.40']);
    expect([...document.querySelectorAll('dt')].map((dt) => dt.textContent)).toEqual(['Model', 'Tags', 'Turns', 'Tokens', 'Branch', 'Created', 'Created from', 'Updated', 'ID']);
    expect(document.querySelector('dl')!.closest('details')!.open).toBe(false);
    document.body.replaceChildren();
    await open({ status: 'backlog', turns: 0 });
    expect(facts()).toEqual(['Claude']);
  });

  it('commits the changes of the person that keep the work from being merged, and names them all', async () => {
    const uncommitted = [{ folder: '/code/tally', files: ['a.go', 'b.go', 'c.go', 'docs/d.md'] }];
    const stop = { problem: 'in_the_way' as const, text: 'main in tally cannot be updated because of your uncommitted changes in a.go, b.go, c.go and 1 more.', uncommitted };
    const { server } = await open({ landing: { accepted_at: '', stop } }, { 'POST /tasks/{id}/done': { status: 'ok' } });
    expect([...document.querySelectorAll('[aria-label="Files to commit"] li')].map((li) => li.textContent)).toEqual(uncommitted[0]!.files);
    expect(control('Retry merge').classList).not.toContain('merges');
    await press('Commit and merge');
    expect(server.sent('POST /tasks/t1/done')).toEqual([{ commit_changes: true }]);
  });

  it('offers no commit when that is not enough', async () => {
    await open({ landing: { accepted_at: '', stop: { problem: 'in_the_way', text: 'main in tally cannot be updated because of an unfinished rebase, merge or bisect.' } } });
    expect(says()).not.toContain('Commit');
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
    expect(router.currentRoute.value.fullPath).toBe('/chat?chat=b');
  });

  it('says when the chat that it comes from was deleted', async () => {
    await open({ from_chat: { chat: 'c', proposal: 'p' } }, { 'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: '' } });
    expect(fact('Created from')).toBe('Deleted chat');
  });

  it('names the event at which it was started, and opens it', async () => {
    const { router } = await open({ from_event: { calendar: 'own', uid: 'e1', start: '2026-03-04T10:00:00Z', title: 'Planning' } });
    expect(fact('Created from')).toBe('Planning');
    await press('Planning');
    expect(router.currentRoute.value).toMatchObject({ path: '/schedule', query: { view: 'week', event: 'e1', at: '2026-03-04T10:00:00Z' } });
  });

  it('links to the issue that it resolves, and to the error that it repairs', async () => {
    const url = 'https://github.com/acme/app/issues/12';
    openWorkspace('one', ['/srv/app'], { github: ['https://github.com/acme/app'] });
    await open({ about: { kind: 'issue', source: 'acme/app', id: '12', title: 'The wrong week', url, closes: true } });
    expect([facts(), fact('Issue')]).toEqual([['Claude'], '#12 The wrong week Closes when merged into the default branch']);
    expect(control('#12 The wrong week').getAttribute('href')).toBe(url);
    document.body.replaceChildren();
    await open({ about: { kind: 'error', source: 's1', id: '4107', title: 'week is undefined', url: 'https://sentry.example/4107' } });
    expect([facts(), control('week is undefined').getAttribute('href')]).toEqual([['Claude'], 'https://sentry.example/4107']);
    document.body.replaceChildren();
    await open({ about: { kind: 'error', source: 's1', id: '4108', title: 'no memory left', url: '' } });
    expect([facts(), fact('Error')]).toEqual([['Claude'], 'no memory left']);
  });

  it.each([1440, 390])('has the model, the spec, the time and the cost below its name, and the rest among the details, in a window of %i', async (width) => {
    windowIs(width);
    const about = { kind: 'issue' as const, source: 'acme/app', id: '12', title: 'The wrong week', url: 'https://github.com/acme/app/issues/12', closes: true };
    const usage = { input_tokens: 1000, output_tokens: 1, cache_read_input_tokens: 0, cache_creation_input_tokens: 0, cost_usd: 1.5 };
    const over = { about, spec_source_path: 'specs/week.md', flow_id: 'crew-2', tags: ['ui', 'priority:high'], budget: { minutes: 45 }, worked_ms: 31 * 60_000, usage };
    await withProjects(SEARCH);
    await open(over, { 'GET /api/flows': [{ slug: 'crew-2', name: 'The crew', steps: [] }], 'GET /api/agents': [] });
    expect(facts()).toEqual(['Claude', 'week', '31 of 45 min', '$1.50']);
    expect([fact('Workflow'), fact('Tags'), fact('Issue')]).toEqual(['The crew', 'high, ui', 'acme/app#12 The wrong week Closes when merged into the default branch']);
    expect(control('acme/app#12 The wrong week').getAttribute('href')).toBe(about.url);
    expect(fact('Project')).toContain('General');
  });

  it('says what became of an issue that the server closes', async () => {
    const about = { kind: 'issue' as const, tracker: 'linear' as const, source: 'ENG', id: 'ENG-7', title: 'The wrong week', url: 'https://linear.app/acme/issue/ENG-7/words', closes: true };
    const at = new Date().toISOString();
    await open({ status: 'done', about });
    expect([facts(), fact('Issue')]).toEqual([['Claude'], 'ENG-7 The wrong week Closes when merged into the default branch']);
    document.body.replaceChildren();
    await open({ status: 'done', about, issue_outcome: { at } });
    expect([facts(), fact('Issue')]).toEqual([['Claude'], 'ENG-7 The wrong week Closed']);
    document.body.replaceChildren();
    await open({ status: 'done', about, issue_outcome: { at, problem: 'Linear rejected the request.' } });
    // It needs the person, so it stands below the name.
    expect([facts(), fact('Issue')]).toEqual([['Claude', 'ENG-7 The wrong week'], 'ENG-7 The wrong week Stays open. Linear rejected the request.']);
    expect(document.querySelector('.facts__warn')!.getAttribute('title')).toBe('Stays open. Linear rejected the request.');
  });

  it('settles there what keeps the work from landing', async () => {
    let questions: object[] = [{ folder: '/code/tally', branch: 'main', here: 1, remote: 2 }];
    const { server } = await open({ status: 'committing', targets: { '/code/tally': 'main' }, landing: { accepted_at: new Date().toISOString(), in: { '/code/tally': { place: 1, held: true } } } }, {
      'GET /git/line-questions': () => ({ questions }), 'POST /git/line-questions': () => { questions = []; return { got: 2 }; },
    });
    expect(says()).toMatch(/Merging\s*for 1s/);
    expect(actions()).toEqual(['Leave queue']);
    expect(says()).toContain('Merging into main is paused: local and remote have diverged.');
    await press('Sync');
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

  it('opens on the overview in every state, and changes the tab only for the person', async () => {
    await open({ status: 'in_progress' });
    expect(tabs()).toEqual(['*Overview', 'Activity', 'Changes']);
    await press('Activity');
    useTaskStore().put(aTask({ id: 't1', status: 'waiting', turns: 1 }));
    await settle();
    expect(tabs()).toContain('*Activity');
  });

  it('runs the app while there is a working copy', async () => {
    const copy = { worktree_paths: { '/srv/app': '/copy' } };
    await open({ ...copy, status: 'in_progress' });
    expect(tabs()).toEqual(['*Overview', 'Activity', 'Changes', 'Preview']);
    useTaskStore().put(aTask({ id: 't1', status: 'done', turns: 1, ...copy })); // it has landed
    await settle();
    expect(tabs()).not.toContain('Preview');
  });

  it('begins each tab at its top, also where all share one scrolling pane', async () => {
    await open();
    const pane = document.querySelector('.open-task__page')!;
    pane.scrollTop = 300;
    await press('Changes');
    expect(pane.scrollTop).toBe(0);
  });

  it('keeps the focus on the selected tab when the page takes a moment to change it', async () => {
    useTaskStore().put(aTask({ status: 'waiting', turns: 1 }));
    serve({});
    const shown = ref('overview');
    await show(defineComponent(() => () => h(TaskPage, {
      task: useTaskStore().find('t1') as TaskRecord, tab: shown.value,
      // As the address does it, which changes after the guards of the router.
      'onUpdate:tab': (t: string) => { setTimeout(() => { shown.value = t; }, 0); },
    })), { pinia });
    document.querySelector<HTMLElement>('[aria-selected="true"]')!.focus();
    await key(document.activeElement!, 'ArrowRight');
    expect(document.activeElement?.textContent?.trim()).toBe('Activity');
  });

  it('shows on the overview only what belongs to the present attempt', async () => {
    const events = [
      event('span_start', { phase: 'agent_turn', label: 'implementation_1' }), event('output', { result: 'An old answer' }),
      event('span_start', { phase: 'agent_turn', label: 'test_2' }), event('output', { result: 'An old report' }),
    ];
    await open({
      status: 'backlog', turns: 0, retry_history: [{ retired_at: '2026-12-25T11:00:00Z', prompt: 'P', status: 'failed', result: 'An old answer', turns: 2, cost_usd: 0 }],
    }, { 'GET /tasks/t1/events': historyOf(events) });
    expect(says()).not.toContain('An old answer');
    expect(says()).not.toContain('An old report');
    await press('Activity');
    FakeStream.of('/tasks/t1/logs').end();
    await settle();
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
    expect(says()).toContain('No response');
    expect(main()).toBe('Resume');
    await press('Resume');
    expect(server.sent('POST /tasks/t1/resume')).toHaveLength(1);
  });

  it('has a dark button to merge only when nothing is open', async () => {
    const run: HookRun = { id: 'r1', name: 'make test', kind: 'command', moment: 'done', of: 'make test', folder: '', trees: {}, started: '2026-12-25T10:00:00Z', ended: '2026-12-25T10:01:00Z', outcome: 'failed' };
    await open({ session_id: 's', hooks: [run] });
    const becomes = async (over: Partial<TaskRecord>) => { useTaskStore().put(aTask({ status: 'waiting', session_id: 's', turns: 1, ...over })); await settle(); return [main(), actions()]; };
    expect([main(), actions()]).toEqual(['', ['Resume', 'Merge']]);
    expect(await becomes({ hooks: [{ ...run, outcome: 'passed' }] })).toEqual(['Merge', ['Merge']]);
    expect(await becomes({ result: 'Shall I also change the docs?' })).toEqual(['', ['Merge']]);
    expect(await becomes({ evidence: { not_checked: 1 } })).toEqual(['', ['Merge']]);
  });

  it('starts a review, or one of another kind, and says that it runs', async () => {
    openWorkspace('one', ['/srv/app']);
    const over = { worktree_paths: { '/srv/app': '/copy' } };
    const { server } = await open(over, { 'POST /tasks/t1/hooks': { status: 'running' }, 'GET /previews/proposals': { programs: [] } });
    await press('Review');
    await press('Review method');
    await press(/^Debate/);
    expect(server.sent('POST /tasks/t1/hooks')).toEqual([{ review: 'one' }, { review: 'debate' }]);
    const run: HookRun = { id: 'r1', name: 'Review', kind: 'review', moment: 'landing', of: 'review', folder: '', trees: {}, started: '2026-12-25T10:00:00Z', method: 'debate' };
    useTaskStore().put(aTask({ status: 'in_progress', turns: 1, hooks: [run], ...over }));
    await settle();
    expect(says()).toContain('Reviewing');
    expect(actions()).not.toContain('Review');
  });

  it('calls the workflow, or the one agent, by its name', async () => {
    const answers = { 'GET /api/flows': [{ slug: 'crew-2', name: 'The crew', steps: [] }], 'GET /api/agents': [{ slug: 'scout', title: 'Pathfinder' }] };
    await open({ flow_id: 'crew-2' }, answers);
    expect([facts(), fact('Workflow')]).toEqual([['Claude'], 'The crew']);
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
    await press('Activity');
    await press('Timeline');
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
    await open({ status: 'in_progress' }, {}, 'changes');
    expect(tabs()).toContain('*Changes');
    useTaskStore().put(aTask({ id: 't1', status: 'waiting', turns: 1 }));
    await settle();
    expect(tabs()).toContain('*Changes');
  });

  it('has only two tabs while nobody has worked on it', async () => {
    await open({ status: 'backlog', turns: 0 }, {}, 'changes');
    expect(tabs()).toEqual(['*Overview', 'Activity']);
  });

  it('goes through its tabs with the arrow keys', async () => {
    await open();
    await key(document.querySelector('[aria-selected="true"]')!, 'ArrowRight');
    expect(tabs()[1]).toBe('*Activity');
    expect(document.activeElement?.textContent?.trim()).toBe('Activity');
    await key(document.activeElement!, 'ArrowLeft');
    await key(document.activeElement!, 'ArrowLeft');
    expect(tabs()[2]).toBe('*Changes');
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

describe('what the agent said', () => {
  const answered = [event('output', { result: 'It greets **you**.', stop_reason: 'end_turn' })];

  it('stands above the field for the next message, which goes to the agent', async () => {
    const { server } = await open({}, { 'GET /tasks/t1/events': historyOf(answered), 'POST /tasks/t1/feedback': { status: 'ok' } });
    expect(document.querySelector('.overview__result strong')?.textContent).toBe('you');
    expect((control('Send') as HTMLButtonElement).disabled).toBe(true); // there is nothing to send
    await fill(document.querySelector('[aria-label="Message to the agent"]')!, 'Shorter, please');
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Shorter, please' }]);
  });

  it('is not said twice when it is the error', async () => {
    const error = 'API Error: overloaded';
    await open({ status: 'failed', failure_category: 'agent_error' }, {
      'GET /tasks/t1/events': historyOf([event('output', { result: error }), event('error', { error })]),
    });
    expect(says()).toContain('Agent error');
    expect(says().split(error)).toHaveLength(2);
  });

  it('shows what the program of the agent has printed when it broke down', async () => {
    await open({ status: 'failed', failure_category: 'container_crash' }, {
      'GET /tasks/t1/events': historyOf([event('error', { error: 'The agent exited with code 3.', detail: 'segfault' })]),
    });
    expect(document.querySelector('.overview__problem')!.textContent).toBe('The agent exited with code 3.\n\nsegfault');
  });
});

describe('messages to the agent', () => {
  const box = () => document.querySelector<HTMLElement>('[aria-label="Message to the agent"]')!;
  const unread = () => document.querySelector('[aria-label="Queued messages"]')?.textContent?.replace(/\s+/g, ' ') ?? '';
  const working = { status: 'in_progress', turns: 2 } as const;

  it('are sent with the key that sends in a chat', async () => {
    const { server } = await open({}, { 'POST /tasks/t1/feedback': { status: 'ok' } });
    await key(box(), 'Enter');
    expect(textIn(box()), 'a line, as there is nothing to send').toBe('\n');
    await fill(box(), 'Shorter');
    await key(box(), 'Enter', { shiftKey: true });
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([]);
    await key(box(), 'Enter');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Shorter' }]);
    useChatPrefs().sendWith = 'cmd-enter';
    await fill(box(), 'Longer');
    await key(box(), 'Enter');
    expect(server.sent('POST /tasks/t1/feedback')).toHaveLength(1);
    await key(box(), 'Enter', { metaKey: true });
    expect(server.sent('POST /tasks/t1/feedback')).toHaveLength(2);
  });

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
    await open({ worktree_paths: { '/srv/app': '/copy' } }, { 'GET /previews/proposals': { programs: [] } });
    await fill(box(), 'Half a sentence');
    for (const tab of ['Overview', 'Activity', 'Changes', 'Preview']) {
      await press(tab);
      expect(tabs()).toContain(`*${tab}`);
      expect([...document.querySelectorAll('[aria-label="Message to the agent"]')].map(textIn)).toEqual(['Half a sentence']);
    }
  });

  it('have a field that stays as it is when somebody uses it, and leaves it', async () => {
    await open({}, { 'GET /tasks/t1/events': historyOf([event('output', { result: 'It greets.' })]) });
    const parts = () => [...document.querySelectorAll('.reply button')].map((b) => b.getAttribute('aria-label'));
    expect(parts()).toEqual(['Insert', 'Send']);
    box().focus();
    await settle();
    expect(parts()).toEqual(['Insert', 'Send']);
    await press('Details');
    expect(parts()).toEqual(['Insert', 'Send']);
  });

  it('take what others say, beside what is written already', async () => {
    const said: Remark = { id: 'r1', person: 'bo', name: 'Bo', text: 'Does it read tabs?\n\nI think it has to.', sent: '2026-12-25T10:00:00Z' };
    const { server } = await open({ ...working, remarks: [said] }, {}, 'overview');
    await fill(box(), 'Look at this:');
    await press('Quote');
    expect(textIn(box())).toBe('Look at this:\n\nBo writes about this task:\n\n> Does it read tabs?\n>\n> I think it has to.');
    expect(box().contains(document.activeElement)).toBe(true);
    // The person sends it, or not.
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([]);
  });

  it('have a field also before the task begins, once there is something to pass on', async () => {
    await open({ status: 'backlog', turns: 0, remarks: [{ id: 'r1', person: 'bo', name: 'Bo', text: 'Not before Friday', sent: '2026-12-25T10:00:00Z' }] });
    expect(box()).toBeNull();
    await press('Quote');
    expect(textIn(box())).toContain('> Not before Friday');
    expect(box().contains(document.activeElement)).toBe(true);
  });

  it('take what the app prints', async () => {
    openWorkspace('one', ['/srv/app'], { workspace: { ...aWorkspace('one', ['/srv/app']).workspace, programs: [{ name: 'web', folder: '/srv/app', within: '', start: 'make dev', variables: '' }] } });
    usePreviews().all = [{ of: 't1', started_at: '2026-12-25T10:00:00Z', programs: [{ name: 'web', phase: 'ended', end: 'itself', code: 2, framed: false }] }];
    await open({ worktree_paths: { '/srv/app': '/copy' } }, {}, 'preview');
    FakeStream.of('/previews/').print('Error: no such module\n');
    await vi.waitFor(() => expect(says()).toContain('no such module'));
    await press('Quote');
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
    await open({ inbox: [toTask('m1', 'The greeting is missing', { from: { kind: 'wallfacer' }, about: 'check' })] });
    expect(unread()).toContain('Sent with your next message.');
    expect(unread()).toContain('From Wallfacer');
    expect(() => control('Edit message')).toThrow();
  });

  it('do not have the report of a check a second time that is among what is open', async () => {
    const run: HookRun = { id: 'r1', name: 'make test', kind: 'command', moment: 'done', of: 'make test', folder: '', trees: {}, started: '2026-12-25T10:00:00Z', ended: '2026-12-25T10:01:00Z', outcome: 'failed' };
    await open({ hooks: [run], inbox: [toTask('m1', 'make test ended with 2', { from: { kind: 'wallfacer' }, about: 'check' }), toTask('m2', 'And the docs')] });
    expect(unread()).toContain('And the docs');
    expect(unread()).not.toContain('make test ended');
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
    expect(unread()).toContain('Sent with your next message.');
    expect(says().split('Paused after 5 turns')).toHaveLength(2);
    expect(control('Resume', document.querySelector('[aria-label="Open"]')!)).toBeTruthy();
  });

  it('say whom the task waits for', async () => {
    await open({ asked: [{ id: 'm2', task: 't3', name: 'Rename the store', asked: '' }] }, {}, 'overview');
    expect(textsIn(document.body)).toContain('Blocked by Rename the store No answer yet');
  });
});

describe('a task that goes on after its work has landed', () => {
  const merges = [{ at: '2026-12-24T10:00:00Z', commits: { '/srv/app': 'abcdef1234' } }, { at: '2026-12-25T10:00:00Z', commits: { '/srv/app': '1234567890' } }];

  it('lists each time, and tells old changes from new ones', async () => {
    await open({ status: 'waiting', merges: merges.slice(0, 1) }, { 'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} } }, 'changes');
    expect(says()).toContain('Unmerged');
    await press('Overview');
    expect(fact('Merged')).toMatch(/^Dec 24/);
    expect(control('Commit abcdef1').getAttribute('href')).toBe('/shipping/commit?folder=/srv/app&commit=abcdef1234');
    useTaskStore().put(aTask({ status: 'done', merges }));
    await settle();
    expect(fact('Merged')).toMatch(/^Dec 24.*abcdef1Dec 25.*1234567$/);
  });

  it('says nothing more of a task that has landed once', async () => {
    await open({ status: 'done', merges: merges.slice(0, 1) }, { 'GET /tasks/t1/diff': { diff: PATCH, behind_counts: {} } }, 'changes');
    expect(says()).toContain('Files');
    await press('Overview');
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
    await forLater();
    await press('Comment', document.querySelector('.diff-below')!);
    expect(cards()).toEqual(['You just now Not sent Not this word']);
    await press('Overview');
    await press('1 comment', document.querySelector('.reply .attached')!);
    await press(/^greeting.go:2/);
    expect(tabs()[2]).toBe('*Changes');
    expect(document.querySelector('.diff-line.is-target')!.textContent).toContain('new');
    await press('Send with 1 comment');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: '', comments: ['c1'] }]);
  });

  it('give a comment to the agent at once while that is ticked, and leave what else is written', async () => {
    const { server } = await open({}, changed(aThread('c1', 'open')), 'changes');
    await fill(field('Message to the agent'), 'Half a sentence');
    await press('Comment on line 1');
    await fill(field('Comment on line 1'), 'Why?');
    await press('Send', document.querySelector('.comment-form')!);
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: '', comments: ['c2'] }]);
    expect(textIn(field('Message to the agent'))).toBe('Half a sentence');
  });

  it('are cut by a thin line, with the name of the function where there is one', async () => {
    const diff = [
      'diff --git a/a.go b/a.go', '--- a/a.go', '+++ b/a.go', '@@ -1 +1 @@', '-a', '+b', '@@ -20 +20 @@ func (s *Server) report(w http.ResponseWriter) {', '-c', '+d',
      '@@ -40 +40 @@', '-e', '+f', '\\ No newline at end of file', '',
    ].join('\n');
    await open({}, { ...changed(), 'GET /tasks/t1/diff': { diff, behind_counts: {} } }, 'changes');
    const cuts = [...document.querySelectorAll('[role="separator"]')];
    expect(cuts.map((c) => [c.getAttribute('aria-label'), c.textContent, c.previousElementSibling!.textContent!.trim().at(-1)])).toEqual([['report', 'report', 'b'], [null, '', 'd']]);
    expect(says()).not.toContain('@@');
    expect(says()).toContain('No newline at end of file');
    expect(document.querySelector('.diff-file [role="img"]')!.getAttribute('aria-label')).toBe('3 lines added, 3 removed');
  });

  it('stand at their lines and not a second time at the field, which stays as it is', async () => {
    await open({}, changed(), 'changes');
    await press('Comment on line 2', document.querySelector('.diff-line.is-add')!);
    await fill(field('Comment on line 2'), 'Not `this` **word**\n\nIt is old.');
    await forLater();
    await press('Comment', document.querySelector('.diff-below')!);
    expect(cards()).toHaveLength(1);
    expect(wordsOf(document.querySelector('.reply .attached')!)).toBe('1 comment');
    expect(() => control('1 comment', document.querySelector('.reply .attached')!)).toThrow();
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
    await forLater();
    await press('Reply', first);
    expect(cards()[1]).toBe('You just now Why? Agent just now It is shorter. You just now Not sent Shorter is not clearer.');
    expect(wordsOf(document.querySelector('.reply .attached')!)).toBe('1 comment');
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
    expect(gone()).toEqual([expect.stringMatching(/^greeting.go old line You just now Words of c1/), expect.stringMatching(/^b.go b := 2 .*Cancel$/)]);
    await press('1 resolved');
    expect(gone()).toHaveLength(3);
    await press('Send with 1 comment');
    expect(server.sent('POST /tasks/t1/comments')).toEqual([{ folder: '', path: 'b.go', removed: false, from: 7, to: 7, lines: 'b := 2', text: 'Name it' }]);
  });

  const PULLS = { '/w/app': { id: 'P8', number: 8, url: 'https://github.example/pull/8' } };
  const onLine = (thread: string, text: string, over: Partial<ReviewComment> = {}): ReviewComment => ({ thread, text, path: 'greeting.go', line: 2, removed: false, code: 'new', resolved: false, url: `https://github.example/${thread}`, replies: [], ...over });
  const at = new Date().toISOString();
  const review = (id: string, author: string, over: Partial<PullReview>): PullReview => ({ id, author, known: true, changes: false, approves: false, text: '', url: '', at, comments: [], ...over });

  it('have what others wrote on GitHub at the lines, with the replies, and the rest above them', async () => {
    const { server } = await open({ pulls: PULLS }, {
      ...changed(aThread('c1', 'given')), 'POST /shipping/reviews/answer': {},
      'GET /shipping/reviews': {
        told: [], comments: [{ author: 'cleo', text: 'When is it out?', url: 'https://github.example/i1', at }],
        reviews: [
          review('R1', 'anna', { changes: true, text: 'Two things.', comments: [
            onLine('T1', 'Too short.', { replies: [{ author: 'bob', text: 'I like it.', url: 'https://github.example/r1', at }] }), onLine('T2', 'A typo.', { code: 'gone' }), onLine('T3', 'Where is the test?', { line: 0, code: '' }),
          ] }),
          review('R2', 'dan', { comments: [onLine('T4', 'Fixed?', { resolved: true })] }),
        ],
      },
    }, 'changes');
    expect(server.calls.filter((c) => c.call === 'GET /shipping/reviews').map((c) => c.query)).toEqual([{ folder: '/w/app', number: '8' }]);
    expect(textsIn(document.querySelector('.diff-below')!)).toBe('anna just now · GitHub Too short. bob just now · GitHub I like it. Reply dan Fixed? Resolved You just now Sent Words of c1 Reply Resolve');
    // Those on a line that is another one now, and on a file as a whole, are with their review.
    expect([...document.querySelectorAll('.reviews > li')].map(textsIn)).toEqual([
      'anna asked for changes just now Reply Two things. greeting.go:2 Reply A typo. greeting.go Reply Where is the test?', 'cleo commented just now Reply When is it out?',
    ]);

    await press('Reply to the comment on greeting.go', document.querySelector('.diff-below')!);
    await fill(field('Your reply to the comment on greeting.go'), 'It is long enough.');
    await press('Post');
    expect(server.sent('POST /shipping/reviews/answer')).toEqual([{ folder: '/w/app', number: 8, thread: 'T1', text: 'It is long enough.' }]);
    // The answer is there once it is posted.
    expect(server.calls.filter((c) => c.call === 'GET /shipping/reviews')).toHaveLength(2);
  });

  it.each([
    ['is not connected', 'github_not_connected', []], ['cannot be reached', 'github_unavailable', ['The comments on GitHub could not be loaded. No answer.Retry']],
  ])('say so when GitHub %s, unless the shipping says it', async (_, code, said) => {
    await open({ pulls: PULLS }, { ...changed(), 'GET /shipping/reviews': new Refusal(502, 'No answer.', code) }, 'changes');
    expect(alerts()).toEqual(said);
  });

  it('say when the comments could not be loaded', async () => {
    await open({}, { ...changed(), 'GET /tasks/t1/comments': new Refusal(500, 'The file is damaged.') }, 'overview');
    expect(alerts()).toEqual(['The comments could not be loaded. The file is damaged. Retry']);
  });

  it('keep the words when a comment was not saved', async () => {
    await open({}, { ...changed(), 'POST /tasks/t1/comments': new Refusal(500, 'The disk is full.') }, 'changes');
    await press('Comment on line 1');
    await fill(field('Comment on line 1'), 'Why?');
    await forLater();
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

describe('the overview', () => {
  /** The headings, and below them the parts that are closed. */
  const parts = () => [...document.querySelectorAll('#open-task-panel h3, .part > summary')].map(wordsOf);
  const REVIEW: HookRun = { id: 'r1', name: 'Review', kind: 'review', moment: 'landing', of: 'review', folder: '', trees: {}, started: '2026-12-25T10:00:00Z', ended: '2026-12-25T10:01:00Z', outcome: 'failed', problems: 1 };
  const REQUIREMENT = { 'GET /tasks/{id}/evidence': { requirements: [{ says: 'It greets', by: 'none' as const }] } };
  const answered = historyOf([
    event('span_start', { phase: 'agent_turn', label: 'implementation_1' }), event('output', { result: 'The work' }),
    event('span_start', { phase: 'agent_turn', label: 'test_2' }), event('output', { result: 'It does not greet' }),
  ]);

  it('begins with what was asked, then with what the agent does, and then with what came out and what is open', async () => {
    await open({ status: 'backlog', turns: 0, depends_on: ['t2'], evidence: { not_checked: 1 } }, { ...REQUIREMENT, 'GET /tasks/t1/events': answered, 'GET /tasks/t2': aTask({ id: 't2', title: 'First this' }) });
    expect(parts()).toEqual(['Task', 'Blocked by', 'Requirements', 'Details']);
    useTaskStore().put(aTask({ status: 'in_progress', turns: 1 }));
    await settle();
    expect(parts()).toEqual(['Task', 'Details']);
    expect(textsIn(document.querySelector('[aria-label="Now"]')!)).toContain('Starting the agent');
    useTaskStore().put(aTask({ status: 'waiting', turns: 1, hooks: [REVIEW] }));
    await settle();
    expect(parts()).toEqual(['Result', 'Open', 'Task', 'Details']);
    expect([...document.querySelectorAll('[aria-label="Open"] .check')].map(textsIn)).toEqual(['Review 1 problem', 'It greets Not checked']);
    expect(document.querySelector('.overview__result')!.textContent).toContain('The work');
  });

  it('has the question of the agent once, with all that it says about it, before everything else, and Reply leads to the field', async () => {
    const result = 'It greets.\n\n**Question:** there are others. Shall I also greet the others?\n\n- All of them\n- Nobody';
    await open({ result, hooks: [REVIEW] }, { 'GET /tasks/t1/events': historyOf([event('output', { result })]) });
    expect(says().split('Shall I also greet')).toHaveLength(2);
    expect(wordsOf(document.querySelector('.overview__result')!)).toBe('It greets.');
    const question = document.querySelector('[aria-label="Question"]')!;
    expect(textsIn(question)).toBe('Question: there are others. Shall I also greet the others? All of them Nobody Reply');
    expect(question.compareDocumentPosition(document.querySelector('h3')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect([...document.querySelectorAll('[aria-label="Open"] .check')].map(textsIn)).toEqual(['Review 1 problem']);
    await press('Reply');
    expect(document.querySelector('[aria-label="Message to the agent"]')!.contains(document.activeElement)).toBe(true);
  });

  it.each([
    ['is ready for the answer to a question', { question: 'How long?' }, 1280, true],
    ['does not hide the question under the keyboard of a phone', { question: 'How long?' }, 390, false],
    ['leaves the focus alone when nothing is asked', { result: 'It greets.' }, 1280, false],
  ])('%s', async (_, over, width, ready) => {
    windowIs(width);
    await open(over);
    expect(document.querySelector('[aria-label="Message to the agent"]')!.contains(document.activeElement)).toBe(ready);
  });

  it('does not lead by keys to a link in the part of an answer that is cut off', async () => {
    const heights = vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(innerHeight);
    const rects = vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) { return { top: this.textContent === 'below' ? 900 : 10, bottom: 400 } as DOMRect; });
    await open({}, { 'GET /tasks/t1/events': historyOf([event('output', { result: '[above](https://a.example) [below](https://b.example)' })]) });
    const hidden = () => [...document.querySelectorAll<HTMLElement>('.overview__result a')].map((a) => a.style.visibility === 'hidden');
    expect(hidden()).toEqual([false, true]);
    await press('More');
    expect(hidden()).toEqual([false, false]);
    heights.mockRestore();
    rects.mockRestore();
  });

  it('has half of the window for a long answer until it is opened', async () => {
    const height = vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockImplementation(function (this: HTMLElement) { return this.textContent!.startsWith('A long') ? innerHeight : 40; });
    const answer = (result: string) => ({ 'GET /tasks/t1/events': historyOf([event('output', { result })]) });
    await open({}, answer('A long answer.'));
    const isCut = () => !!document.querySelector('.long-text--cut');
    expect(isCut()).toBe(true);
    await press('More');
    expect(isCut()).toBe(false);
    await press('Less');
    expect(isCut()).toBe(true);
    document.body.replaceChildren();
    await open({}, answer('A short one.'));
    expect(isCut()).toBe(false);
    expect(() => control('More')).toThrow();
    height.mockRestore();
  });

  it('is what an old link to the verification leads to', async () => {
    await open({ status: 'in_progress' }, {}, 'verification');
    expect(tabs()[0]).toBe('*Overview');
  });

  it('is not what an old link to the events or the timeline leads to', async () => {
    for (const tab of ['events', 'timeline']) {
      await open({ status: 'waiting' }, {}, tab);
      expect(tabs()).toContain('*Activity');
    }
  });

  it('has what a check found, and the line above the title only what needs the person', async () => {
    await open({ hooks: [REVIEW], evidence: { shown: 0, not_checked: 1 }, failure_category: 'silent', inbox: [toTask('m1', 'More')] }, REQUIREMENT);
    expect([...document.querySelectorAll('.open-task__notes > li')].map(wordsOf)).toEqual(['No response']);
    expect([...document.querySelectorAll('.check')].map(textsIn)).toEqual(['Review 1 problem', 'It greets Not checked']);
  });

  it('has why it has failed once, above the words of the failure', async () => {
    await open({ status: 'failed', failure_category: 'container_crash' }, { 'GET /tasks/t1/events': historyOf([event('error', { error: 'exit status 1' }), event('error', { error: 'exit status 2' })]) });
    expect(document.querySelector('.open-task__notes')).toBeNull();
    expect(parts()).toEqual(['Agent crashed', 'Task', 'Details']);
    expect(main()).toBe('Resume');
    expect(wordsOf(document.querySelector('.overview__problem')!)).toBe('exit status 2');
    expect(says().split('Agent crashed')).toHaveLength(2);
  });

  it('has earlier versions of the prompt, the last one first', async () => {
    await open({ status: 'backlog', turns: 0, prompt: 'Now', prompt_history: ['First', 'Second'] });
    await press('2 earlier');
    expect(wordsOf(document.querySelector('.prompt__earlier')!)).toMatch(/2 earlier ?Second ?First/);
  });
});

it('has one open field, for the agent, until somebody answers the team', async () => {
  const remarks: Remark[] = [{ id: 'r1', person: 'bo', name: 'Bo', text: 'Does it read tabs?', sent: '2026-12-25T10:00:00Z' }];
  await open({ remarks }, { 'POST /tasks/{id}/remarks/read': null }, 'overview');
  const fields = () => [...document.querySelectorAll('[contenteditable="true"], textarea')].map((f) => f.getAttribute('aria-label'));
  expect(fields()).toEqual(['Message to the agent']);
  await press('Reply');
  expect(fields()).toEqual(['Reply to the team', 'Message to the agent']);
});

describe('beside the task', () => {
  it('stand the tasks that take its work back, and whose work it takes back', async () => {
    const other = useTaskStore();
    other.put(aTask({ id: 't2', title: 'Revert “Greeting”', status: 'committing', takes_back: 't1' }));
    await open({ status: 'done', takes_back: 't0' }, { 'GET /tasks/t0': aTask({ id: 't0', title: 'Hello', status: 'done' }) });
    const list = (title: string) => textsIn([...document.querySelectorAll('h3')].find((h) => h.textContent === title)!.closest('section')!);
    expect(list('Reverted by')).toBe('Reverted by Merging Revert “Greeting”');
    expect(list('Reverts')).toBe('Reverts Done Hello');
  });

  it('stand its facts', async () => {
    await open({
      model_override: 'claude-opus-4-6', branch_name: 'task/1', worktree_paths: { '/home/me/greeting': '/w' }, tags: ['priority:high'],
      usage: { input_tokens: 1000, output_tokens: 2000, cache_read_input_tokens: 9000, cache_creation_input_tokens: 0, cost_usd: 1.5 },
    });
    expect(facts()).toEqual(['Opus 4.6', '$1.50']);
    expect([fact('Model'), fact('Tags')]).toEqual(['Opus 4.6', 'high']);
    expect(fact('Tokens')).toBe('10k input, 9k cached, 2k output');
    expect(says()).not.toContain('Pull request');
  });
});

describe('the budget of a task', () => {
  const usage = { input_tokens: 100_000, output_tokens: 1, cache_read_input_tokens: 800_000, cache_creation_input_tokens: 300_000, cost_usd: 3.1 };
  const parts = () => [...document.querySelectorAll('.facts__used')].map((p) => `${p.classList.contains('facts__warn') ? 'over: ' : ''}${p.textContent}`);

  it('stands beside what is used, in the place of the time and the cost', async () => {
    await open({ budget: { minutes: 45, cost_usd: 5 }, worked_ms: 31 * 60_000, usage });
    expect(parts()).toEqual(['31 of 45 min', '$3.10 of $5.00']);
  });

  it('is marked where it is used up, and asks nothing', async () => {
    await open({ budget: { minutes: 30, cost_usd: 5, tokens: 1_000_000 }, worked_ms: 31 * 60_000, usage });
    expect(parts()).toEqual(['over: 31 of 30 min', '$3.10 of $5.00', 'over: 1.2M of 1M tokens']);
    expect(document.querySelector('.overview__problem')).toBeNull();
    expect(main()).toBe('Merge');
    useTaskStore().put(aTask({ status: 'done', budget: { minutes: 30 }, worked_ms: 31 * 60_000 }));
    await settle();
    expect(parts()).toEqual(['31 of 30 min']); // nothing can be done about it
  });
});

describe('on a phone', () => {
  beforeEach(() => { windowIs(390); });
  const said: Remark = { id: 'r1', person: 'bo', name: 'Bo', text: 'Does it read tabs?', sent: '2026-12-25T10:00:00Z' };

  it('has the main step and the field for the agent at the foot', async () => {
    const { server } = await open({ status: 'waiting' }, { 'POST /tasks/{id}/feedback': { status: 'ok' } });
    expect(fieldAtFoot()).toBe(field('Message to the agent'));
    expect(atFoot().some((e) => e.contains(document.querySelector('.actions__main')))).toBe(true);
    await fill(field('Message to the agent'), 'Nearly.');
    await press('Send');
    expect(server.sent('POST /tasks/t1/feedback')).toEqual([{ message: 'Nearly.' }]);
  });

  it('begins the changes with the files, and a press opens one', async () => {
    const other = PATCH.replaceAll('greeting.go', 'farewell.go');
    await open({}, {
      'GET /tasks/{id}/diff': { diff: PATCH + other, behind_counts: {} },
      'GET /tasks/{id}/commits': [{ repository: '/w/app', hash: 'abcdef1234', subject: 'Greet', author: 'Claude', authored_at: '2026-12-25T10:00:00Z', patch: '' }],
      ...commentsOnTask([aThread('c1', 'given', { path: 'farewell.go' }), aThread('c2', 'given', { path: 'gone.go' })]),
    }, 'changes');
    const files = () => [...document.querySelectorAll<HTMLElement>('.diff-file')];
    expect(files().map((f) => [wordsOf(f.querySelector('.path-line')!), f.querySelector('[role="img"]')!.getAttribute('aria-label')])).toEqual([
      ['greeting.go', '1 line added, 1 removed'], ['farewell.go', '1 line added, 1 removed'],
    ]);
    expect(document.querySelectorAll('.diff-line')).toHaveLength(0);
    const after = (el: Element) => !!(files()[1]!.compareDocumentPosition(el) & Node.DOCUMENT_POSITION_FOLLOWING);
    expect([after(document.querySelector('.commit')!), after(document.querySelector('.comment')!)]).toEqual([true, true]);
    await press(/^farewell.go/);
    expect(files().map((f) => f.querySelectorAll('.diff-line').length)).toEqual([0, 3]);
    await press('Comment on line 2', document.querySelector('.diff-line.is-add')!);
    expect(fieldAtFoot()).toBe(field('Comment on line 2'));
  });

  it('has everything else that can be done in the one menu of the bar', async () => {
    const pull = { repositories: [], offered: true };
    const { server } = await open({ worktree_paths: { '/srv/app': '/copy' }, branch_name: 'task/1' }, { 'GET /tasks/{id}/pr': pull, 'POST /tasks/t1/hooks': { status: 'running' }, 'POST /tasks/t1/done': { status: 'ok' } });
    expect(actions()).toEqual([]);
    expect(main()).toBe('Merge');
    expect(document.querySelector('.topbar')!.contains(control('More actions'))).toBe(true);
    await press('More actions');
    expect([...document.querySelectorAll('[role="menuitem"]')].map((el) => el.getAttribute('aria-label') ?? textsIn(el))).toEqual(['Resume', 'Review', 'Review · Consensus', 'Review · Debate', 'Sync', 'Create pull request', 'Cancel', 'Delete']);
    // Nobody can tell the three from their names.
    expect(['Review', 'Review · Consensus', 'Review · Debate'].map((name) => control(name).getAttribute('aria-description'))).toEqual([
      'One other agent checks the work', 'Several agents check it, then vote', 'A reviewer and the agent discuss it',
    ]);
    await press('Review · Debate');
    await press('More actions');
    await press('Create pull request');
    expect([server.sent('POST /tasks/t1/hooks'), server.sent('POST /tasks/t1/done')]).toEqual([[{ review: 'debate' }], [{ pull_request: true }]]);
  });

  it('gives the foot to a comment on a line until it is sent or left', async () => {
    await open({}, { 'GET /tasks/{id}/diff': { diff: PATCH, behind_counts: {} }, ...commentsOnTask([]) }, 'changes');
    await press('Comment on line 2', document.querySelector('.diff-line.is-add')!);
    expect(fieldAtFoot()).toBe(field('Comment on line 2'));
    await press('Comment', atFoot()[0]).catch(() => { /* There is nothing in it yet. */ });
    await fill(field('Comment on line 2'), 'Not this word');
    await forLater();
    await press('Comment', fieldAtFoot()!.closest<HTMLElement>('.at-foot')!);
    expect(fieldAtFoot()).toBe(field('Message to the agent'));
    expect(control('Send with 1 comment')).toBeTruthy();
  });

  it('shows a comment that was begun earlier at its line, and goes on with it at the foot', async () => {
    const diff = { 'GET /tasks/{id}/diff': { diff: PATCH, behind_counts: {} }, ...commentsOnTask([]) };
    await open({}, diff, 'changes');
    await press('Comment on line 2', document.querySelector('.diff-line.is-add')!);
    await fill(field('Comment on line 2'), 'Not this word');
    await press('Overview');
    expect(fieldAtFoot()).toBe(field('Message to the agent'));
    await press('Changes');
    expect(fieldAtFoot()).toBe(field('Message to the agent'));
    await press(/^Not this word/);
    expect(textIn(fieldAtFoot()!)).toBe('Not this word');
  });

  it('has the question of the agent without a button, since the field is at the foot already', async () => {
    await open({ result: 'Shall I also greet the others?' });
    expect(textsIn(document.querySelector('[aria-label="Question"]')!)).toBe('Shall I also greet the others?');
    expect(fieldAtFoot()).toBe(field('Message to the agent'));
  });

  it('answers the team when somebody asks for that', async () => {
    await open({ remarks: [said] }, { 'POST /tasks/{id}/remarks/read': null }, 'overview');
    expect(fieldAtFoot()).toBe(field('Message to the agent'));
    await press('Reply');
    expect(fieldAtFoot()).toBe(field('Reply to the team'));
    await press('Cancel');
    expect(fieldAtFoot()).toBe(field('Message to the agent'));
  });
});
