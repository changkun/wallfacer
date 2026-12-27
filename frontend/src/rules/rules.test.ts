// What the rules of an organization change on the screens of a workspace.
import { beforeEach, describe, expect, it } from 'vitest';
import { settingsWith } from '../../tests/models';
import { alerts, aWorkspace, control, FakeStream, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';
import { underRules } from '../../tests/rules';
import { aTask } from '../../tests/task';
import type { Task, WorkspaceState } from '../api/types';
import AutomationMenu from '../board/AutomationMenu.vue';
import TaskCard from '../board/TaskCard.vue';
import ChatComposer from '../chat/ChatComposer.vue';
import RoutineCard from '../board/RoutineCard.vue';
import RoutineList from '../routines/RoutineList.vue';
import { useLiveTasks } from '../shell/useLiveTasks';
import WorkspaceDialog from '../shell/WorkspaceDialog.vue';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import NewTaskDialog from '../task/NewTaskDialog.vue';
import { useRulesStore } from './rules';
import { NO_RULES } from './words';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/srv/app', '/srv/tool']);
  useConfigStore().server = settingsWith();
});
const tomorrow = () => new Date(Date.now() + 86_400_000).toISOString();

describe('the automation', () => {
  const on: WorkspaceState['automation'] = { autoimplement: true, autotest: false, review: false, autosubmit: true, autosync: false, repair: false, revise: false };

  it('shows a switch that a rule holds back as off, with whose rule it is', async () => {
    openWorkspace('one', ['/srv/app'], { automation: on });
    underRules({ alone: 'start' }, { idle: ['autosubmit', 'autosync', 'autotest', 'review'] });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    const submit = control('Submit') as HTMLButtonElement;
    expect([submit.disabled, submit.getAttribute('aria-checked')]).toEqual([true, 'false']);
    expect(submit.closest('li')!.textContent).toContain('Off by a rule of Acme.');
    const implement = control('Implement') as HTMLButtonElement;
    expect([implement.disabled, implement.getAttribute('aria-checked')]).toEqual([false, 'true']);

    // It is what the person has chosen that comes back.
    useRulesStore().here = null;
    await settle();
    expect(control('Submit').getAttribute('aria-checked')).toBe('true');
  });

  it('is off on its button when rules hold all of it back', async () => {
    openWorkspace('one', ['/srv/app'], { automation: on });
    underRules({ alone: 'nothing' }, { idle: Object.keys(on) });
    await show(AutomationMenu, { pinia });
    expect(control('Automation: off')).toBeTruthy();
  });
});

describe('a card', () => {
  const notes = async (over: Partial<Task>) => {
    const { host } = await show(TaskCard, { pinia, props: { task: aTask(over) } });
    return [...host.querySelectorAll('.task-notes li')].map((n) => [wordsOf(n), n.getAttribute('title') ?? n.querySelector('[title]')?.getAttribute('title')]);
  };

  it('says that a rule holds the task', async () => {
    const held = { rule: 'task_cost', text: 'In Acme a task costs at most $5.' } as const;
    expect(await notes({ status: 'waiting', held })).toEqual([['Held by a rule', held.text]]);
    expect((await notes({ status: 'backlog', held }))[0]).toEqual(['Held by a rule', held.text]);
  });

  it('promises no start at a date that a rule does not let it have', async () => {
    const later = { status: 'backlog' as const, scheduled_at: tomorrow() };
    expect((await notes(later))[0][0]).toMatch(/^Starts /);
    underRules({ alone: 'nothing' }, { idle: ['autoimplement'] });
    expect(await notes(later)).toEqual([['Waits for you to start it', expect.stringContaining('a rule of Acme')]]);
  });
});

it('a routine says that it does not run by itself, in the list and on the board', async () => {
  serve({ 'GET /api/flows': [] });
  const task = aTask({ kind: 'routine', title: 'Weekly cleanup', routine_enabled: true });
  useTaskStore().replace([task]);
  const inTheList = await show(RoutineList, { pinia });
  const onTheBoard = await show(RoutineCard, { pinia, props: { task } });
  const both = () => [inTheList, onTheBoard].map(({ host }) => host.textContent!.includes('Runs only by hand, by a rule of Acme'));
  expect(both()).toEqual([false, false]);
  underRules({ alone: 'nothing' }, { idle: ['autoimplement'] });
  await settle();
  expect(both()).toEqual([true, true]);
});

describe('a choice of the model', () => {
  const options = () => [...document.querySelectorAll('[role=option]')].map((o) => [wordsOf(o), o.getAttribute('aria-disabled')]);

  it.each([
    ['for a task', NewTaskDialog, 'Model', { open: true }],
    ['for a chat', ChatComposer, 'Model for the next message', { chat: 'c1' }],
  ])('%s offers those that a rule allows, and says why not the others', async (_, screen, field, props) => {
    serve({ 'GET /api/flows': [], 'GET /agent/commands': [], 'GET /files': [] });
    underRules({ accounts: ['claude'] });
    await show(screen, { pinia, props });
    if ('open' in props) await press(/^More options/);
    await press(field);
    expect(options()).toContainEqual(['Sonnet Claude', null]);
    expect(options()).toContainEqual(['Cursor Not allowed by Acme', 'true']);
    // This is worth knowing first: to connect it would not help.
    expect(options()).toContainEqual(['OpenAI Not allowed by Acme', 'true']);
  });
});

describe('the settings of a workspace', () => {
  const settings = async (id: string, answer: unknown = { holders: {} }) => {
    serve({ 'GET /api/coordination/status': {}, 'GET /shipping/proposals': { proposals: [] }, 'GET /rules/holders': answer });
    useWorkspacesStore().workspaces = ['one', 'two'].map((w) => aWorkspace(w, ['/srv/app', '/srv/tool']).workspace);
    await show(WorkspaceDialog, { pinia });
    useUiStore().editWorkspaceId = id;
    await settle();
    return document.querySelector('.app-dialog')!;
  };

  it('have the rules, and what they change here', async () => {
    underRules({ land: 'pull', recorded: true, firm: ['land'] }, { lands: { '/srv/app': 'pull' } });
    const dialog = await settings('one');
    expect(dialog.textContent).toContain('Rules of Acme');
    expect([...dialog.querySelectorAll('.rule-list li')].map(wordsOf)).toEqual([
      expect.stringMatching(/^Work lands by a pull request, without exception ?Work in app lands by a pull request, in place of what is chosen under Shipping\.$/), 'Each commit says who accepted it',
    ]);
  });

  it('say which of them GitHub holds as well', async () => {
    underRules({ land: 'pull', review: 'person', owners_release: true, recorded: true });
    const dialog = await settings('one', { holders: { land: 'host', review: 'wallfacer', release: 'unknown' } });
    expect([...dialog.querySelectorAll('.rule-list li')].map((li) => li.querySelector('.row-help')?.textContent)).toEqual([
      'GitHub holds it, too.', 'Only Wallfacer holds it. On GitHub people can do otherwise.', 'Whether GitHub holds it, too, is not known.', undefined,
    ]);
  });

  it('say what the person has spent of the limit for a month', async () => {
    underRules({ month_cost_usd: 200 }, { spent: 42.1 });
    expect((await settings('one')).textContent).toContain('You have spent $42.10 this month.');
  });

  it('say so when that cannot be loaded, and still have the rules', async () => {
    underRules({ land: 'pull' });
    const dialog = await settings('one', new Refusal(500, 'The server is busy.'));
    expect(dialog.textContent).toContain('Work lands by a pull request');
    expect(alerts().join()).toContain('Whether GitHub holds them, too, could not be loaded. The server is busy.');
  });

  it('do not have them for another workspace than the one that is open', async () => {
    underRules({ land: 'pull' });
    expect((await settings('two')).textContent).not.toContain('Rules of Acme');
  });
});

it('follow the stream, and are gone with the workspace', async () => {
  serve({});
  await show({ setup: () => { useLiveTasks(); return () => null; } }, { pinia });
  const rules = useRulesStore();
  FakeStream.of('/tasks/stream').send('rules', { organization: 'Acme', owner: false, rules: { ...NO_RULES, land: 'pull' }, lands: {}, idle: [] });
  expect(rules.here?.rules.land).toBe('pull');
  FakeStream.of('/tasks/stream').send('rules', null);
  expect(rules.here).toBeNull();
  underRules({ land: 'pull' });
  openWorkspace('two');
  expect(rules.here).toBeNull();
});
