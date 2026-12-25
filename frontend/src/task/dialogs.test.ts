import { beforeEach, describe, expect, it } from 'vitest';
import { Refusal, alerts, control, fill, key, press, serve, settle, show, stores } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { ServerConfig } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useTaskStore } from '../stores/tasks';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import EditTaskDialog from './EditTaskDialog.vue';
import NewTaskDialog from './NewTaskDialog.vue';
import { useNewTaskStore } from './newTask';

let pinia: ReturnType<typeof stores>;
let closed: number;
beforeEach(() => {
  pinia = stores();
  closed = 0;
  useConfigStore().server = {
    sandboxes: ['claude', 'codex'], default_sandbox: 'claude', sandbox_usable: { claude: true, codex: false }, sandbox_reasons: { codex: 'No key is set.' },
  } as unknown as ServerConfig;
});
const flows = [
  { slug: 'implement', name: 'Implement', builtin: true, steps: [{ agent_slug: 'impl' }] },
  { slug: 'crew', name: 'Crew', builtin: true, agentic: true, dynamic: true, topology: { shape: 'supervised' } },
];
const says = () => document.body.textContent!.replace(/\s+/g, ' ');
const prompt = () => document.querySelector<HTMLTextAreaElement>('textarea[aria-label="What the agent should do"]')!;
const options = () => [...document.querySelectorAll<HTMLElement>('[role="option"]')];
const field = (name: string) => [...document.querySelectorAll('label')].find((l) => l.textContent!.includes(name))!.querySelector<HTMLInputElement>('input, textarea')!;

describe('a new task', () => {
  const open = () => show(NewTaskDialog, { pinia, props: { open: true, onClose: () => { closed++; } } });
  const server = (over: Record<string, unknown> = {}) => serve({ 'GET /api/flows': flows, 'POST /api/tasks': aTask({ id: 'n' }), ...over });

  it('is sent with everything that was set, and the form is empty afterwards', async () => {
    const s = server();
    await open();
    await fill(prompt() as never, 'Greet');
    const tag = document.querySelector<HTMLInputElement>('[aria-label="Add a tag"]')!;
    await fill(tag, 'ui, docs');
    tag.dispatchEvent(new Event('blur'));
    await press(/^More options/);
    await fill(field('Cost limit'), '2.5');
    await fill(field('Model'), 'opus');
    await key(prompt(), 'Enter', { metaKey: true });
    expect(s.sent('POST /api/tasks')).toEqual([{ prompt: 'Greet', flow: 'implement', tags: ['ui', 'docs'], max_cost_usd: 2.5, model: 'opus' }]);
    expect(closed).toBe(1);
    expect(useNewTaskStore().untouched).toBe(true);
  });

  it('does not wait for tasks of a workspace that is no longer open', async () => {
    const task = useNewTaskStore();
    Object.assign(task.form, { prompt: 'Greet', dependsOn: ['a'] });
    useConfigStore().server = { ...useConfigStore().server!, workspace_id: 'other' };
    await settle();
    expect([task.form.prompt, task.form.dependsOn]).toEqual(['Greet', []]);
  });

  it('says when the fleets could not be loaded, and asks again', async () => {
    let refuse = true;
    server({ 'GET /api/flows': () => (refuse ? new Refusal(500, 'The disk is full.') : flows) });
    await open();
    expect(alerts().join()).toContain('The fleets could not be loaded. The disk is full.');
    refuse = false;
    await press('Try again');
    expect(alerts().join()).not.toContain('fleets');
  });

  it('leaves Enter and Backspace to an input method while it composes a tag', async () => {
    server();
    await open();
    const task = useNewTaskStore();
    task.form.tags = ['ui'];
    await settle();
    const tag = document.querySelector<HTMLInputElement>('[aria-label="Add a tag"]')!;
    await key(tag, 'Backspace', { isComposing: true });
    expect(task.form.tags).toEqual(['ui']);
    await fill(tag, 'jie');
    await key(tag, 'Enter', { isComposing: true });
    expect([task.form.tags, tag.value]).toEqual([['ui'], 'jie']);
  });

  it('keeps what was written when it is closed, and when the server refuses', async () => {
    server({ 'POST /api/tasks': new Refusal(400, 'The model is not known.') });
    await open();
    await fill(prompt() as never, 'Greet');
    await press('Add the task');
    expect(alerts().join()).toContain('Nothing was added. The model is not known.');
    expect(closed).toBe(0);
    await press('Close');
    expect(useNewTaskStore().form.prompt).toBe('Greet');
    expect(localStorage.getItem('wallfacer-new-task-draft')).toContain('Greet');
    await press('Clear');
    expect(prompt().value).toBe('');
    expect(localStorage.getItem('wallfacer-new-task-draft')).toBeNull();
  });

  it('may be several, one for each paragraph', async () => {
    const s = server({ 'POST /api/tasks/batch': { tasks: [] } });
    await open();
    await fill(prompt() as never, 'One\n\nTwo');
    const split = document.querySelector<HTMLInputElement>('input[type="checkbox"]')!;
    split.click();
    await settle();
    expect(says()).toContain('(2 tasks)');
    await press('Add 2 tasks');
    expect(s.sent('POST /api/tasks/batch')).toEqual([{ tasks: [{ prompt: 'One', flow: 'implement' }, { prompt: 'Two', flow: 'implement' }] }]);
  });

  it('says why a harness cannot be chosen', async () => {
    server();
    await open();
    await press(/^More options/);
    await press('Harness');
    const codex = options().find((o) => o.textContent!.includes('Codex'))!;
    expect(codex.getAttribute('aria-disabled')).toBe('true');
    expect(codex.textContent).toContain('No key is set.');
  });

  it('says that a task with a set time needs the automation, while that is off', async () => {
    server();
    await open();
    await press('When it starts');
    options().find((o) => o.textContent!.includes('Not before'))!.click();
    await settle();
    expect(says()).toContain('It starts by itself only while “Implement” is on');
    expect((control('Add the task') as HTMLButtonElement).title).toBe('Write what the agent should do.');
    useConfigStore().server!.autoimplement = true;
    await settle();
    expect(says()).not.toContain('It starts by itself only');
  });

  it('can wait for others', async () => {
    const s = server();
    useTaskStore().replace([aTask({ id: 'a', title: 'First' }), aTask({ id: 'r', title: 'Nightly', kind: 'routine' }), aTask({ id: 'b', title: 'Second', status: 'in_progress' })]);
    await open();
    await fill(prompt() as never, 'Greet');
    await press('Choose tasks');
    expect(options().map((o) => o.textContent!.trim())).toEqual(['SecondIn progress', 'FirstBacklog']);
    options()[1].click();
    await settle();
    await press('Add the task');
    expect(s.sent('POST /api/tasks')).toEqual([{ prompt: 'Greet', flow: 'implement', depends_on: ['a'] }]);
  });
});

describe('a task in the backlog', () => {
  const task = aTask({ id: 'a', prompt: 'Greet', timeout: 90, tags: ['ui'], max_cost_usd: 2 });
  const Page = { components: { EditTaskDialog, ConfirmDialog }, props: ['task'], emits: ['close'], template: '<EditTaskDialog :task="task" @close="$emit(\'close\')" /><ConfirmDialog />' };
  const open = () => {
    useTaskStore().replace([task]);
    return show(Page, { pinia, props: { task, onClose: () => { closed++; } } });
  };

  it('is sent only what has changed', async () => {
    const s = serve({ 'PATCH /api/tasks/a': aTask({ ...task, prompt: 'Wave' }) });
    await open();
    expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
    await fill(prompt() as never, 'Wave');
    await press('Save');
    expect(s.sent('PATCH /api/tasks/a')).toEqual([{ prompt: 'Wave' }]);
    expect(useTaskStore().find('a')?.prompt).toBe('Wave');
    expect(closed).toBe(1);
  });

  it('asks before changes are lost', async () => {
    serve({});
    await open();
    await fill(prompt() as never, 'Wave');
    await press('Cancel');
    expect(says()).toContain('Leave without saving?');
    await press('Go on writing');
    expect(closed).toBe(0);
    await press('Cancel');
    await press('Leave');
    expect(closed).toBe(1);
  });

  it('stays open with the reason when the server refuses', async () => {
    serve({ 'PATCH /api/tasks/a': new Refusal(409, 'It has left the backlog.') });
    await open();
    await fill(prompt() as never, 'Wave');
    await press('Save');
    expect(alerts().join()).toContain('The task was not changed. It has left the backlog.');
    expect(closed).toBe(0);
  });
});
