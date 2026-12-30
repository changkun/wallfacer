import { setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { alerts, aWorkspace, control, field, fill, key, later, openWorkspace, press, Refusal, selectedIn, serve, settle, show, stores, textIn, textsIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { aFile, aKept, drop, keeping, listed } from '../../tests/files';
import { settingsWith } from '../../tests/models';
import { aTask } from '../../tests/task';
import type { AttachedFile, Flow } from '../api/types';
import { addDays, dateField } from '../lib/days';
import { time } from '../lib/format';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useToastStore } from '../ui/toast';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import NewRoutine from '../routines/NewRoutine.vue';
import EditTaskDialog from './EditTaskDialog.vue';
import NewTaskDialog from './NewTaskDialog.vue';
import { useNewTaskStore } from './newTask';

let pinia: ReturnType<typeof stores>;
let closed: number;
beforeEach(() => {
  pinia = stores();
  closed = 0;
  useConfigStore().server = settingsWith();
});
const flows: Flow[] = [
  { slug: 'implement', name: 'Implement', builtin: true, steps: [{ agent_slug: 'impl', agent_name: 'Implementation' }] },
  { slug: 'crew', name: 'Crew', builtin: true, dynamic: true, topology: 'supervised', steps: [] },
];
const says = () => document.body.textContent!.replace(/\s+/g, ' ');
const prompt = () => field('Task');
const FILES = 'Files to attach';
const options = () => [...document.querySelectorAll<HTMLElement>('[role="option"]')];
/** Adds one of the fields that most tasks do not need. */
async function add(option: string) {
  await press('Insert');
  await press(option, document.querySelector('[role="menu"]')!);
}
/** What is set, a row for each thing. */
const rows = () => [...document.querySelectorAll('[aria-label="Options"] .option')].map((row) => {
  const name = row.querySelector('.option__name')!.textContent!;
  return `${name}: ${row.textContent!.replace(name, '').replace(/\s+/g, ' ').trim()}`;
});
/** When it starts, beside the button that sends it. */
const start = () => wordsOf(control(/^Schedule/));
const escape = () => key(document.activeElement!, 'Escape');

describe('a new task', () => {
  const open = () => show(NewTaskDialog, { pinia, props: { open: true, onClose: () => { closed++; } } });
  const server = <Call extends string>(over?: Answers<Call>) => serve({ 'GET /api/flows': flows, 'GET /api/agents': [], 'POST /tasks': aTask({ id: 'n' }) }, over);

  it('is sent with everything that was set, and the form is empty afterwards', async () => {
    const s = server();
    await open();
    await fill(prompt(), 'Greet');
    await add('Tags');
    expect(document.activeElement).toBe(field('Add tag'));
    await fill(field('Add tag'), 'ui, docs'); // the last one is still being typed
    await escape();
    await add('Budget');
    const [minutes, dollars] = [field('Time, in minutes'), field('Cost, in US dollars')] as HTMLInputElement[];
    expect([minutes.value, dollars.value]).toEqual(['', '']);
    await fill(minutes, '45');
    await fill(dollars, '5');
    await escape();
    await add('Requirements');
    expect(document.activeElement).toBe(field('Requirements'));
    await fill(field('Requirements'), 'It says hello');
    await press(/^Model:/);
    await press('Older');
    await press('Opus 4.6');
    expect(rows()).toEqual(['Requirements: It says hello', 'Tags: ui, docs', 'Budget: 45 min, $5']);
    expect(start()).toBe('Backlog');
    expect(closed).toBe(0);
    await key(prompt(), 'Enter', { metaKey: true });
    expect(s.sent('POST /tasks')).toEqual([{ prompt: 'Greet', criteria: 'It says hello', tags: ['ui', 'docs'], budget: { minutes: 45, cost_usd: 5 }, model: 'claude-opus-4-6' }]);
    expect(closed).toBe(1);
    expect(useNewTaskStore().untouched).toBe(true);
  });

  it('shows only what every task has, and drops an option that stays empty', async () => {
    server();
    await open();
    expect([rows(), start()]).toEqual([[], 'Backlog']);
    await press('Insert');
    expect([...document.querySelectorAll('[role^="menuitem"]')].map(wordsOf)).toEqual(['Files…', 'Templates', 'Tags', 'Blocked by', 'Requirements', 'Budget', 'Workflow']);
    await escape();
    for (const option of ['Tags', 'Blocked by', 'Budget', 'Workflow']) {
      await add(option);
      expect(rows(), option).toHaveLength(1);
      await escape();
      expect(rows(), option).toEqual([]);
    }
    await add('Requirements');
    prompt().focus();
    await settle();
    // Nothing moves under the pointer that has left it.
    expect(field('Requirements')).toBeTruthy();
    // Each Escape has closed one thing, and the window is still there.
    expect(closed).toBe(0);
    await escape();
    expect(closed).toBe(1);
  });

  it('keeps a field open while its last value is taken out of it', async () => {
    server();
    await open();
    await add('Tags');
    await fill(field('Add tag'), 'ui,');
    await press('Remove tag ui');
    expect(rows()).toEqual(['Tags: None']);
    await fill(field('Add tag'), 'docs');
    await key(field('Add tag'), 'Enter');
    await key(field('Add tag'), 'Enter');
    expect(() => field('Add tag')).toThrow();
    expect(rows()).toEqual(['Tags: docs']);
    await add('Requirements');
    await fill(field('Requirements'), 'It waves');
    await fill(field('Requirements'), '');
    expect(field('Requirements')).toBeTruthy();
  });

  it('is added from a panel by the same key as from the text', async () => {
    const s = server();
    await open();
    await fill(prompt(), 'Greet');
    await add('Tags');
    await fill(field('Add tag'), 'ui');
    await key(field('Add tag'), 'Enter', { ctrlKey: true });
    expect(s.sent('POST /tasks')).toEqual([{ prompt: 'Greet', tags: ['ui'] }]);
    expect(closed).toBe(1);
  });

  it('can begin with a ready text, in which the person fills in a part', async () => {
    server();
    await open();
    await fill(prompt(), '/f');
    expect(options().map((o) => o.textContent)).toEqual(['/fix Fix a bug with a test']);
    await key(prompt(), 'Enter');
    expect(selectedIn(prompt())).toBe('what goes wrong, and what should happen');
    expect(textIn(prompt())).toMatch(/^Fix this bug: what goes wrong, and what should happen\. Find the cause/);
    // One task for each paragraph still makes one of it.
    expect(textIn(prompt())).not.toContain('\n');
  });

  it('has the ready text about specs where the repository has some', async () => {
    server();
    openWorkspace('one', ['/srv/app']);
    await open();
    const place = useOpenWorkspaceStore().state!.workspace.specs_at['/srv/app'];
    place.folder = 'docs/specs';
    await fill(prompt(), '/cond');
    await key(prompt(), 'Enter');
    expect(textIn(prompt())).toContain('into docs/specs/ideas.md');
    place.folder = ''; // in the app, where the agent of a task has no access
    await fill(prompt(), '/cond');
    expect(options()).toEqual([]);
  });

  it('has no ready text in the middle of another', async () => {
    server();
    await open();
    await fill(prompt(), 'Serve it from /');
    expect(options()).toEqual([]);
  });

  it('does not wait for tasks of a workspace that is no longer open', async () => {
    const task = useNewTaskStore();
    Object.assign(task.form, { prompt: 'Greet', dependsOn: ['a'] });
    openWorkspace('two');
    await settle();
    expect([task.form.prompt, task.form.dependsOn]).toEqual(['Greet', []]);
  });

  it('says when the workflows could not be loaded, and asks again', async () => {
    let refuse = true;
    server({ 'GET /api/flows': () => (refuse ? new Refusal(500, 'The disk is full.') : flows) });
    await open();
    await add('Workflow');
    expect(alerts().join()).toContain('The workflows could not be loaded. The disk is full.');
    refuse = false;
    await press('Retry');
    expect(alerts().join()).not.toContain('workflows');
  });

  it('names the workflow of the workspace, and is given another one or a single agent', async () => {
    openWorkspace('one', ['/srv/app'], { workspace: { ...aWorkspace('one', ['/srv/app']).workspace, workflow: 'crew' } });
    const s = server({ 'GET /api/agents': [{ slug: 'scout', title: 'Pathfinder' }, { slug: 'impl', title: 'Implementation', builtin: true }, { slug: 'title', title: 'Title', builtin: true, every_task: true }] });
    await open();
    // What is chosen for all new tasks is not said again.
    expect(says()).not.toContain('Crew');
    await fill(prompt(), 'Greet');
    await add('Workflow');
    expect(rows()).toEqual(['Workflow: Crew']);
    // What the others do is the workflow Implement, or done for every task anyway.
    expect(textsIn(document.querySelector('[role="listbox"]')!)).toMatch(/Single agent Pathfinder$/);
    await press(/^Pathfinder/);
    expect(rows()).toEqual(['Workflow: Pathfinder']);
    await press('Add');
    expect(s.sent('POST /tasks')).toEqual([{ prompt: 'Greet', flow: 'agent/scout' }]);
  });

  it('leaves Enter and Backspace to an input method while it composes a tag', async () => {
    server();
    await open();
    const task = useNewTaskStore();
    task.form.tags = ['ui'];
    await settle();
    await press('Tags: ui');
    const tag = field('Add tag') as HTMLInputElement;
    await key(tag, 'Backspace', { isComposing: true });
    expect(task.form.tags).toEqual(['ui']);
    await fill(tag, 'jie');
    await key(tag, 'Enter', { isComposing: true });
    expect([task.form.tags, tag.value]).toEqual([['ui'], 'jie']);
  });

  it('keeps what was written when it is closed, and when the server refuses', async () => {
    server({ 'POST /tasks': new Refusal(400, 'The model is not known.') });
    await open();
    await fill(prompt(), 'Greet');
    await press('Add');
    expect(alerts().join()).toContain('The task was not added. The model is not known.');
    expect(closed).toBe(0);
    await press('Close');
    expect(useNewTaskStore().form.prompt).toBe('Greet');
    expect(localStorage.getItem('wallfacer-new-task-draft')).toContain('Greet');
    await press('Clear');
    expect(textIn(prompt())).toBe('');
    expect(localStorage.getItem('wallfacer-new-task-draft')).toBeNull();
  });

  it('takes its files with it, which outlive the page and stay in their workspace', async () => {
    const s = server(keeping());
    await open();
    await fill(prompt(), 'As in the picture');
    await drop(prompt(), { files: [aFile('wanted.png', 'x', 'image/png')] });
    expect(useNewTaskStore().untouched).toBe(false);
    pinia = stores(); // the page is loaded again
    document.body.replaceChildren();
    await open();
    setActivePinia(pinia); // the page before is still at work here, and makes its own the active one
    expect(listed(FILES)).toEqual(['wanted.png']);
    openWorkspace('two');
    await settle();
    expect(listed(FILES)).toEqual([]);
    openWorkspace('one');
    await settle();
    await press('Add');
    expect(s.sent('POST /tasks')).toEqual([{ prompt: 'As in the picture', files: ['f1'] }]);
    expect(localStorage.getItem('wallfacer-new-task-files:one')).toBeNull();
  });

  it('is not sent before the server has its files', async () => {
    const { answer, give } = later<AttachedFile>();
    const s = server({ 'POST /attachments': () => answer });
    await open();
    await fill(prompt(), 'Greet');
    await drop(prompt(), { files: [aFile('a.txt')] });
    await key(prompt(), 'Enter', { metaKey: true });
    expect(control('Add').title).toBe('A file is still uploading.');
    give(aKept('f1', 'a.txt'));
    await settle();
    await key(prompt(), 'Enter', { metaKey: true });
    expect(s.sent('POST /tasks')).toEqual([{ prompt: 'Greet', files: ['f1'] }]);
  });

  /** What starts it, as the button in sight is called. */
  const send = () => document.querySelector('.sheet-write .btn:not(.quiet)')!.textContent;
  async function schedule(way: string) {
    await press(/^Schedule/);
    await press(way);
  }

  it('has one button, called after when an agent begins', async () => {
    const s = server({ 'POST /routines': {} });
    await open();
    expect(send()).toBe('Add');
    for (const [way, name] of [['Now', 'Start'], ['Backlog', 'Add'], ['Now', 'Start'], ['Date', 'Add'], ['Repeat', 'Add']]) {
      await schedule(way!);
      expect(send(), way).toBe(name);
      if (way === 'Date' || way === 'Repeat') await escape(); // out of its fields
    }
    expect(document.querySelectorAll('.dialog .btn:not(.quiet)')).toHaveLength(1);
    await schedule('Now');
    await fill(prompt(), 'Greet');
    await press('Start');
    expect(s.sent('POST /tasks')).toEqual([{ prompt: 'Greet', start: true }]);
    expect(closed).toBe(1);
    expect(useToastStore().toasts).toEqual([]);
  });

  it('starts as the last one did, and the keys press the same button', async () => {
    const s = server();
    await open();
    await schedule('Now');
    pinia = stores(); // the page is loaded again
    document.body.replaceChildren();
    await open();
    setActivePinia(pinia); // as above
    expect([start(), send()]).toEqual(['Now', 'Start']);
    expect(useNewTaskStore().untouched).toBe(true);
    await fill(prompt(), 'Greet');
    await key(prompt(), 'Enter', { metaKey: true });
    // A date is of one task, and no habit.
    await schedule('Date');
    await escape();
    await fill(prompt(), 'Wave');
    await key(prompt(), 'Enter', { ctrlKey: true });
    expect([start(), send()]).toEqual(['Now', 'Start']);
    await schedule('Backlog');
    await fill(prompt(), 'Bow');
    await key(prompt(), 'Enter', { ctrlKey: true });
    expect([start(), send()]).toEqual(['Backlog', 'Add']);
    expect(s.sent('POST /tasks').map((b) => (b as { start?: boolean }).start)).toEqual([true, undefined, undefined]);
  });

  it('starts with the others of its text', async () => {
    const s = server({ 'POST /tasks/batch': { tasks: [] } });
    await open();
    await fill(prompt(), 'One\n\nTwo');
    useNewTaskStore().form.split = true;
    await schedule('Now');
    await press('Start');
    expect(s.sent('POST /tasks/batch')).toEqual([{ tasks: [{ prompt: 'One' }, { prompt: 'Two' }], start: true }]);
  });

  it('may be several, one for each paragraph', async () => {
    const s = server({ 'POST /tasks/batch': { tasks: [] } });
    await open();
    await fill(prompt(), 'One\n\nTwo');
    await press('Split into 2 tasks');
    await press('Add');
    expect(s.sent('POST /tasks/batch')).toEqual([{ tasks: [{ prompt: 'One' }, { prompt: 'Two' }] }]);
  });

  it('has the model in the field, at the left of the button that adds it', async () => {
    server();
    await open();
    const buttons = [...prompt().closest('.prompt-box')!.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') ?? wordsOf(b));
    expect(buttons.slice(-2)).toEqual(['Model: Auto (Claude)', 'Add']);
  });

  it('says why a model cannot be chosen, and takes any that is written', async () => {
    const s = server();
    await open();
    await fill(prompt(), 'Greet');
    await press(/^Model:/);
    const codex = options().find((o) => o.textContent!.includes('Codex'))!;
    expect(codex.getAttribute('aria-disabled')).toBe('true');
    expect(codex.querySelector('[title]')!.getAttribute('aria-label')).toContain('OpenAI is not connected.');
    codex.click();
    await settle();
    await press('OpenCode');
    const find = field('Search or enter a model');
    await fill(find, 'google/gemini-3');
    await key(find, 'Enter');
    expect(control(/^Model:/).title).toBe('Model: google/gemini-3');
    await key(prompt(), 'Enter', { metaKey: true });
    expect(s.sent('POST /tasks')).toMatchObject([{ model: 'opencode:google/gemini-3' }]);
  });

  it('gives a task a time at which it starts', async () => {
    const s = server();
    await open();
    await fill(prompt(), 'Greet');
    await press('Schedule: Backlog');
    await press('Date');
    const tomorrow = `${dateField(addDays(Date.now(), 1))}T09:00`;
    expect(textIn(field('Date and time'))).toBe(tomorrow);
    expect(document.activeElement).toBe(field('Date and time'));
    expect(start()).toBe(`Tomorrow, ${time(tomorrow)}`);
    await fill(field('Date and time'), '');
    expect(control('Add').title).toBe('Choose a date and time.');
    await fill(field('Date and time'), '2047-01-04T09:30');
    await press('Add');
    expect(s.sent('POST /tasks')).toMatchObject([{ prompt: 'Greet', scheduled_at: new Date('2047-01-04T09:30').toISOString() }]);
  });

  it('becomes a routine, or has no time again', async () => {
    const s = server({ 'POST /routines': aTask({ id: 'r', kind: 'routine' }) });
    await open();
    await fill(prompt(), 'Greet');
    await add('Tags');
    await fill(field('Add tag'), 'ui,');
    await press(/^Schedule/);
    await press('Repeat');
    expect(start()).toBe(`Every day at ${time(new Date(2026, 0, 1, 9).getTime())}`);
    await escape();
    // A routine waits for no task.
    await press('Insert');
    expect(() => control('Blocked by')).toThrow();
    await escape();
    await press(/^Schedule/);
    await press('Backlog');
    expect(start()).toBe('Backlog');
    expect(() => control('Repeat')).toThrow();
    await press(/^Schedule/);
    await press('Repeat');
    await press('Add');
    expect(s.sent('POST /routines')).toMatchObject([{ prompt: 'Greet', tags: ['ui'], daily: { at: '09:00' } }]);
  });

  it('is called a routine when it repeats, and the notice leads to the routines', async () => {
    const s = server({ 'POST /routines': {} });
    const { router } = await open();
    const title = () => document.querySelector('[role="dialog"] h2')!.textContent;
    expect(title()).toBe('New task');
    await fill(prompt(), 'Check the links');
    await press(/^Schedule/);
    await press('Repeat');
    expect(title()).toBe('New routine');
    await press('Add');
    expect(s.sent('POST /routines')).toHaveLength(1);
    const [toast] = useToastStore().toasts;
    expect([toast.message, toast.action?.label]).toEqual(['Routine added.', 'Open']);
    toast.action!.run();
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/schedule?tab=routines');
  });

  it('can be a routine from the start, which is empty as long as nothing is written', async () => {
    serve({ 'GET /api/flows': flows, 'GET /api/agents': [], 'POST /routines': {} });
    const title = () => document.querySelector('[role="dialog"] h2')!.textContent;
    await show(NewRoutine, { pinia });
    expect(title()).toBe('New routine');
    expect(() => control('Clear')).toThrow();
    await fill(prompt(), 'Check the links');
    await press('Clear');
    expect([title(), textIn(prompt())]).toEqual(['New routine', '']);
  });

  describe('on a phone', () => {
    beforeEach(() => windowIs(390));

    const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')!;
    /** The field with the text, which stands at the foot of the sheet. */
    const parts = () => [...dialog().querySelector('.sheet-write .prompt-box')!.querySelectorAll('button')].map((b) => b.getAttribute('aria-label') ?? b.textContent);

    it('is a sheet whose field has all that can be added, and the one button', async () => {
      const s = server();
      await open();
      expect(dialog().classList.contains('is-sheet')).toBe(true);
      expect(document.activeElement).toBe(prompt());
      expect(parts()).toEqual(['Insert', 'Formatting', 'Schedule: Backlog', 'Model: Auto (Claude)', 'Add']);
      expect(start()).toBe('Backlog');
      await schedule('Now');
      expect(parts().at(-1)).toBe('Start');
      await fill(prompt(), 'Fix the rail');
      await press('Start');
      expect(s.sent('POST /tasks')).toEqual([{ prompt: 'Fix the rail', start: true }]);
    });

    it('has the tools of the text only while they are asked for', async () => {
      server();
      await open();
      await press('Formatting');
      expect(parts()).toContain('Bold');
      await press('Formatting');
      expect(parts()).not.toContain('Bold');
    });

    it('says above the button why it was not added', async () => {
      server({ 'POST /tasks': new Refusal(400, 'The model is not known.') });
      await open();
      await fill(prompt(), 'Fix the rail');
      await press('Add');
      expect(alerts()).toEqual(['The task was not added. The model is not known.']);
      expect(closed).toBe(0);
    });

    it('stands above the keyboard, with its line', async () => {
      server();
      const all = document.documentElement.clientHeight || 800;
      const seen = Object.assign(new EventTarget(), { height: all, offsetTop: 0, scale: 1 });
      Object.defineProperty(document.documentElement, 'clientHeight', { configurable: true, value: all });
      vi.stubGlobal('visualViewport', seen);
      const keyboardCovers = (px: number) => { seen.height = all - px; seen.dispatchEvent(new Event('resize')); };
      const overlay = () => document.querySelector<HTMLElement>('.app-dialog')!.style.getPropertyValue('--covered');
      await open();
      expect(overlay()).toBe('');
      keyboardCovers(300);
      await settle();
      expect(overlay()).toBe('300px');
      keyboardCovers(0);
      await settle();
      expect(overlay()).toBe('');
      vi.unstubAllGlobals();
    });
  });

  it('can wait for others', async () => {
    const s = server();
    useTaskStore().replace([aTask({ id: 'a', title: 'First' }), aTask({ id: 'r', title: 'Nightly', kind: 'routine' }), aTask({ id: 'b', title: 'Second', status: 'in_progress' })]);
    await open();
    await fill(prompt(), 'Greet');
    await schedule('Now');
    expect(send()).toBe('Start');
    await add('Blocked by');
    expect(options().map((o) => o.textContent!.trim())).toEqual(['RunningSecond', 'BacklogFirst']);
    options()[1].click();
    await settle();
    // It would be blocked at once.
    expect(send()).toBe('Add');
    await press('Schedule: Backlog');
    expect((control('Now') as HTMLButtonElement).disabled).toBe(true);
    await escape();
    options()[1].click();
    await settle();
    expect(send(), 'free again').toBe('Start');
    options()[1].click();
    await settle();
    expect(rows()).toEqual(['Blocked by: First']);
    await press('Add');
    expect(s.sent('POST /tasks')).toEqual([{ prompt: 'Greet', depends_on: ['a'] }]);
  });

  it('no longer waits for one that was deleted, once that is taken away', async () => {
    server({ 'GET /tasks/gone': new Refusal(404, 'There is no such task.') });
    useNewTaskStore().form.dependsOn = ['gone'];
    useTaskStore().replace([aTask({ id: 'a', title: 'First' })]);
    await open();
    await press(/^Blocked by: /);
    expect(options()).toHaveLength(2);
    options()[0].click();
    await settle();
    expect(useNewTaskStore().form.dependsOn).toEqual([]);
  });
});

describe('a task in the backlog', () => {
  const task = aTask({ id: 'a', prompt: 'Greet', tags: ['ui'], budget: { minutes: 90, cost_usd: 2 } });
  const Page = { components: { EditTaskDialog, ConfirmDialog }, props: ['task'], emits: ['close'], template: '<EditTaskDialog :task="task" @close="$emit(\'close\')" /><ConfirmDialog />' };
  const open = () => {
    useTaskStore().replace([task]);
    return show(Page, { pinia, props: { task, onClose: () => { closed++; } } });
  };

  it('shows what it has, and is changed in the same rows', async () => {
    const s = serve({ 'GET /api/flows': flows, 'GET /api/agents': [], 'PATCH /tasks/a': aTask(task) });
    await open();
    expect([rows(), start()]).toEqual([['Tags: ui', 'Budget: 90 min, $2'], 'Backlog']);
    await press('Budget: 90 min, $2');
    await fill(field('Time, in minutes'), '');
    await fill(field('Cost, in US dollars'), '');
    await escape();
    await press(/^Schedule/);
    expect(() => control('Repeat')).toThrow();
    await escape();
    await press('Save');
    expect(s.sent('PATCH /tasks/a')).toEqual([{ budget: {} }]);
  });

  it('is sent only what has changed', async () => {
    const s = serve({ 'PATCH /tasks/a': aTask({ ...task, prompt: 'Wave' }) });
    await open();
    expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
    await fill(prompt(), 'Wave');
    await press('Save');
    expect(s.sent('PATCH /tasks/a')).toEqual([{ prompt: 'Wave', was: { prompt: 'Greet' } }]);
    expect(useTaskStore().find('a')?.prompt).toBe('Wave');
    expect(closed).toBe(1);
  });

  describe('whose text was changed elsewhere meanwhile', () => {
    afterEach(() => { vi.restoreAllMocks(); });
    /** The server has another text than the form, and takes one that was written for its own. */
    const changed = (now: { prompt: string; criteria: string }) => serve({
      'PATCH /tasks/a': (body: { was: Partial<typeof now> }) => (
        Object.entries(body.was).every(([part, was]) => now[part as keyof typeof now] === was) ? aTask({ ...task, ...now, ...body })
          : new Refusal(409, 'The text was changed.', 'task_text_changed', now)),
    });

    it('is not written over before the person has read the other one', async () => {
      const s = changed({ prompt: 'Greet in Latin', criteria: '' });
      const brought = vi.spyOn(Element.prototype, 'scrollIntoView');
      await open();
      await fill(prompt(), 'Wave');
      await press('Save');
      expect(brought.mock.contexts.map((e) => (e as Element).getAttribute('aria-label'))).toEqual(['The task was changed elsewhere']);
      expect(says()).toContain('This task was changed elsewhere.');
      expect(says()).toContain('Greet in Latin');
      expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
      expect(textIn(prompt())).toBe('Wave');
      await key(prompt(), 'Enter', { metaKey: true });
      expect(s.sent('PATCH /tasks/a')).toHaveLength(1);
      expect(closed).toBe(0);
      await press('Keep mine');
      expect(s.sent('PATCH /tasks/a').at(-1)).toEqual({ prompt: 'Wave', was: { prompt: 'Greet in Latin' } });
      expect(closed).toBe(1);
    });

    it('is the one to go on from, when the person takes it', async () => {
      const s = changed({ prompt: 'Greet in Latin', criteria: '' });
      await open();
      await fill(prompt(), 'Wave');
      await press('Save');
      await press('Use other');
      expect(textIn(prompt())).toBe('Greet in Latin');
      expect(says()).not.toContain('changed elsewhere');
      expect((control('Save') as HTMLButtonElement).disabled).toBe(true);
      await fill(prompt(), 'Greet in Latin, twice');
      await press('Save');
      expect(s.sent('PATCH /tasks/a').at(-1)).toEqual({ prompt: 'Greet in Latin, twice', was: { prompt: 'Greet in Latin' } });
      expect(closed).toBe(1);
    });

    it('is asked about for the part that both have changed', async () => {
      const s = changed({ prompt: 'Greet', criteria: 'It speaks Latin' });
      await open();
      await fill(prompt(), 'Wave');
      await add('Requirements');
      await fill(field('Requirements'), 'It waves');
      await press('Save');
      expect(says()).toContain('It speaks Latin');
      await press('Use other');
      expect(textIn(prompt())).toBe('Wave');
      await press('Save');
      expect(s.sent('PATCH /tasks/a').at(-1)).toEqual({ prompt: 'Wave', was: { prompt: 'Greet' } });
      expect(closed).toBe(1);
    });
  });

  it('has its files, and is sent the list that it is to have', async () => {
    const withFile = { ...task, files: [aKept('f0', 'was here.txt')] };
    const s = serve({ ...keeping(), 'PATCH /tasks/a': aTask(withFile) });
    await show(Page, { pinia, props: { task: withFile } });
    expect(document.querySelector(`[aria-label="${FILES}"] a`)!.getAttribute('href')).toBe('/api/o/local/w/one/tasks/a/files/was%20here.txt');
    await drop(prompt(), { files: [aFile('new.txt')] });
    expect([...document.querySelectorAll(`[aria-label="${FILES}"] a`)].at(-1)!.getAttribute('href')).toBe('/api/o/local/w/one/attachments/f1');
    await press('Save');
    expect(s.sent('PATCH /tasks/a')).toEqual([{ files: ['f0', 'f1'] }]);
  });

  it('asks before changes are lost', async () => {
    serve({});
    await open();
    await fill(prompt(), 'Wave');
    await press('Close');
    expect(says()).toContain('Discard changes?');
    await press('Cancel');
    expect(closed).toBe(0);
    await press('Close');
    await press('Discard');
    expect(closed).toBe(1);
  });

  it('stays open with the reason when the server refuses', async () => {
    serve({ 'PATCH /tasks/a': new Refusal(409, 'It has left the backlog.') });
    await open();
    await fill(prompt(), 'Wave');
    await press('Save');
    expect(alerts().join()).toContain('The task was not saved. It has left the backlog.');
    expect(closed).toBe(0);
  });
});
