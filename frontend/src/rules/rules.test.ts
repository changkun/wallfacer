// What the rules of an organization change on the screens of a workspace.
import { beforeEach, describe, expect, it } from 'vitest';
import { settingsWith } from '../../tests/models';
import { joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, FakeStream, openWorkspace, press, Refusal, serve, settle, show, stores, switched, wordsOf, type Answer } from '../../tests/page';
import { underRules } from '../../tests/rules';
import { showSettings } from '../../tests/settings';
import { aTask } from '../../tests/task';
import type { Task } from '../api/types';
import AutomationMenu from '../board/AutomationMenu.vue';
import TaskCard from '../board/TaskCard.vue';
import ChatComposer from '../chat/ChatComposer.vue';
import RoutineCard from '../board/RoutineCard.vue';
import RoutineList from '../routines/RoutineList.vue';
import { useLiveTasks } from '../shell/useLiveTasks';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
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
  const on = switched('autoimplement', 'autosubmit');

  it('shows a switch that a rule holds back as off, with whose rule it is', async () => {
    openWorkspace('one', ['/srv/app'], { automation: { ...on, release: 'week' }, automation_rows: ['autoimplement', 'autosubmit', 'release'] });
    underRules({ alone: 'start' }, { idle: ['autosubmit', 'release'] });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    const submit = control('Merge') as HTMLButtonElement;
    expect([submit.disabled, submit.getAttribute('aria-checked')]).toEqual([true, 'false']);
    expect(submit.closest('li')!.textContent).toContain('Off by a rule of Acme');
    const release = control('Release') as HTMLButtonElement;
    expect([release.disabled, wordsOf(release)]).toEqual([true, 'Off']);
    const implement = control('Start') as HTMLButtonElement;
    expect([implement.disabled, implement.getAttribute('aria-checked')]).toEqual([false, 'true']);

    // It is what the person has chosen that comes back.
    useRulesStore().here = null;
    await settle();
    expect(control('Merge').getAttribute('aria-checked')).toBe('true');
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

  it('promises no start at a date that a rule does not let it have', async () => {
    const later = { status: 'backlog' as const, scheduled_at: tomorrow() };
    expect((await notes(later))[0][0]).toMatch(/^Starts /);
    underRules({ alone: 'nothing' }, { idle: ['autoimplement'] });
    expect(await notes(later)).toEqual([['Manual start', 'Acme does not allow automatic starts']]);
  });
});

it('a routine says that it does not run by itself, in the list and on the board', async () => {
  serve({ 'GET /api/flows': [], 'GET /api/agents': [] });
  const task = aTask({ kind: 'routine', title: 'Weekly cleanup', routine_enabled: true });
  useTaskStore().replace([task]);
  const inTheList = await show(RoutineList, { pinia });
  const onTheBoard = await show(RoutineCard, { pinia, props: { task } });
  const why = 'Manual only: Acme does not allow automatic runs';
  // A row of the list has room for the state, and the reason in its tooltip.
  const both = () => [
    wordsOf(inTheList.host.querySelector('li')!).includes('Manual only') && !!inTheList.host.querySelector(`[title*="${why}"]`),
    onTheBoard.host.textContent!.includes(why),
  ];
  expect(both()).toEqual([false, false]);
  underRules({ alone: 'nothing' }, { idle: ['autoimplement'] });
  await settle();
  expect(both()).toEqual([true, true]);
});

describe('a choice of the model', () => {
  const options = () => [...document.querySelectorAll('[role=option]')].map((o) => [wordsOf(o), o.getAttribute('aria-disabled'), o.querySelector('[role=img][title]')?.getAttribute('title')]);

  it.each([
    ['for a task', NewTaskDialog, /^Model:/, { open: true }],
    ['for a chat', ChatComposer, /^Model:/, { chat: 'c1' }],
  ])('%s offers those that a rule allows, and says why not the others', async (_, screen, field, props) => {
    serve({ 'GET /api/flows': [], 'GET /api/agents': [], 'GET /agent/commands': [], 'GET /files': { files: [] } });
    underRules({ accounts: ['claude'] });
    await show(screen, { pinia, props });
    await press(field);
    expect(options()).toContainEqual(['Sonnet', null, undefined]);
    expect(options()).toContainEqual(['Cursor CLINot allowed', 'true', 'Not allowed by Acme']);
    // This is worth knowing first: to connect it would not help.
    expect(options()).toContainEqual(['CodexNot allowed', 'true', 'Not allowed by Acme']);
  });
});

describe('the settings of a workspace', () => {
  const settings = async (id: string, answer: Answer<'GET /rules/holders'> = { holders: {} }) => {
    serve({ 'GET /api/organizations': joined(), 'GET /rules/holders': answer });
    useWorkspacesStore().workspaces = ['one', 'two'].map((w) => aWorkspace(w, ['/srv/app', '/srv/tool']).workspace);
    await showSettings(pinia, 'team', id);
    return document.querySelector('main')!;
  };

  it('have the rules, and what they change here', async () => {
    underRules({ land: 'pull', recorded: true, firm: ['land'] }, { lands: { '/srv/app': 'pull' } });
    const dialog = await settings('one');
    expect(dialog.querySelector('section[aria-label="Rules"]')).not.toBeNull();
    expect([...dialog.querySelectorAll('.rule-list li')].map(wordsOf)).toEqual([
      expect.stringMatching(/^Changes are merged by pull request \(no exceptions\) ?In app, changes are merged by pull request, overriding the Shipping setting\.$/), 'Commits record who approved the work',
    ]);
  });

  it('say which of them GitHub holds as well', async () => {
    underRules({ land: 'pull', review: 'person', owners_release: true, recorded: true });
    const dialog = await settings('one', { holders: { land: 'host', review: 'wallfacer', release: 'unknown' } });
    expect([...dialog.querySelectorAll('.rule-list li')].map((li) => li.querySelector('.row-end')?.textContent)).toEqual([
      'Enforced on GitHub', 'Not enforced on GitHub', 'Unknown on GitHub', undefined,
    ]);
  });

  it('say so when that cannot be loaded, and still have the rules', async () => {
    underRules({ land: 'pull' });
    const dialog = await settings('one', new Refusal(500, 'The server is busy.'));
    expect(dialog.textContent).toContain('Changes are merged by pull request');
    expect(alerts().join()).toContain('The GitHub settings could not be loaded. The server is busy.');
  });

  it('do not have them for another workspace than the one that is open', async () => {
    underRules({ land: 'pull' });
    expect((await settings('two')).querySelector('section[aria-label="Rules"]')).toBeNull();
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
