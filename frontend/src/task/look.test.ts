import { beforeEach, expect, test } from 'vitest';
import { alerts, control, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf } from '../../tests/page';
import { aTask } from '../../tests/task';
import type { LookFile } from '../api/types.gen';
import { useBranchFacts } from '../board/facts';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useTaskStore } from '../stores/tasks';
import { useDialogStore } from '../ui/dialog';
import { useToastStore } from '../ui/toast';
import { useTaskActions } from './actions';
import { notesOf } from './notes';
import TaskDialogs from './TaskDialogs.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });
const file = (path: string, print = 'p1', folder = '/code/tally'): LookFile => ({ folder, path, print });
const patch = (path: string, line: string) => `diff --git a/${path} b/${path}\nnew file mode 100644\n--- /dev/null\n+++ b/${path}\n@@ -0,0 +1 @@\n+${line}\n`;
const task = aTask({ id: 'a', status: 'waiting' });
const lookFirst = (...files: LookFile[]) => new Refusal(409, 'A person looks at some of these changes before they land.', 'task_look_first', { files });

async function accept(answers: Record<string, unknown>) {
  const server = serve(answers);
  let actions!: ReturnType<typeof useTaskActions>;
  await show({ components: { TaskDialogs }, setup() { actions = useTaskActions(); }, template: '<TaskDialogs />' }, { pinia });
  useTaskStore().replace([task]);
  await actions.run(task, 'done');
  await settle();
  return server;
}
const shown = () => [...document.querySelectorAll('.diff-file__name')].map(wordsOf);

test('work with changes that a person looks at is accepted once they were shown', async () => {
  let asked = 0;
  const server = await accept({
    'POST /tasks/a/done': () => (asked++ ? {} : lookFirst(file('db/1.sql'))),
    'GET /tasks/a/diff': { diff: patch('src/a.go', 'package a') + patch('db/1.sql', 'create table a;'), behind_counts: {} },
  });
  expect(shown()).toEqual(['db/1.sql']);
  expect(document.body.textContent).toContain('create table a;');
  expect(useToastStore().toasts).toEqual([]);
  await press('I have looked at them. Accept the work');
  expect(server.sent('POST /tasks/a/done')).toEqual([{}, { looked_at: [file('db/1.sql')] }]);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

test('what is said about a rule goes with the look, before and after it', async () => {
  const against = (rule: string) => new Refusal(409, `The rule ${rule} is against it.`, 'rule', { rule, excusable: true });
  const answers = [against('land'), lookFirst(file('db/1.sql')), against('review'), {}];
  const say = async (reason: string) => {
    useDialogStore().setPromptValue(reason);
    useDialogStore().accept();
    await settle();
  };
  const server = serve({ 'POST /tasks/a/done': () => answers.shift(), 'GET /tasks/a/diff': { diff: patch('db/1.sql', 'one'), behind_counts: {} } });
  let actions!: ReturnType<typeof useTaskActions>;
  await show({ components: { TaskDialogs }, setup() { actions = useTaskActions(); }, template: '<TaskDialogs />' }, { pinia });
  useTaskStore().replace([task]);
  const done = actions.run(task, 'done');
  await settle();
  await say('the site is down');
  await done;
  await settle();
  await press('I have looked at them. Accept the work');
  await say('one line');
  const land = { rule: 'land', reason: 'the site is down' };
  expect(server.sent('POST /tasks/a/done').slice(1)).toEqual([
    { anyway: [land] }, { anyway: [land], looked_at: [file('db/1.sql')] }, { anyway: [land, { rule: 'review', reason: 'one line' }], looked_at: [file('db/1.sql')] },
  ]);
  expect(document.querySelector('[role="dialog"]')).toBeNull();
});

test('what has changed meanwhile is shown again', async () => {
  const answers = [lookFirst(file('db/1.sql'), file('db/2.sql')), lookFirst(file('db/2.sql', 'p2')), {}];
  let read = 0;
  const server = await accept({
    'POST /tasks/a/done': () => answers.shift(),
    'GET /tasks/a/diff': () => ({ diff: patch('db/1.sql', 'one') + patch('db/2.sql', read++ ? 'drop everything' : 'two'), behind_counts: {} }),
  });
  await press('I have looked at them. Accept the work');
  expect(alerts()).toEqual(['The work was not accepted. Some of it has changed meanwhile. Look at it again.']);
  expect(document.body.textContent).toContain('drop everything');
  await press('I have looked at them. Accept the work');
  expect(server.sent('POST /tasks/a/done').at(-1)).toEqual({ looked_at: [file('db/1.sql'), file('db/2.sql', 'p2')] });
});

test('nothing is accepted by a look that ends early', async () => {
  const server = await accept({ 'POST /tasks/a/done': lookFirst(file('db/1.sql')), 'GET /tasks/a/diff': new Refusal(500, 'The changes could not be read.') });
  expect((control('I have looked at them. Accept the work') as HTMLButtonElement).disabled).toBe(true);
  await press('Not now');
  expect(document.querySelector('[role="dialog"]')).toBeNull();
  expect(server.sent('POST /tasks/a/done')).toHaveLength(1);
});

test('of two repositories only the files of the one that is named are shown', async () => {
  await accept({
    'POST /tasks/a/done': lookFirst(file('db/1.sql', 'p1', '/code/web')),
    'GET /tasks/a/diff': { diff: `=== tally ===\n${patch('db/1.sql', 'of tally')}=== web ===\n${patch('db/1.sql', 'of web')}`, behind_counts: {} },
  });
  expect(shown()).toHaveLength(1);
  expect(document.body.textContent).toContain('of web');
});

test('the card says that there is something to look at, where the workspace asks for it', async () => {
  const server = serve({ 'GET /tasks/to-look-at': { files: { a: [file('db/1.sql'), file('db/2.sql')] } }, 'GET /tasks/behind': { behind: {} }, 'GET /shipping': { repositories: [], coming: [], others: [], others_total: 0 } });
  let facts!: ReturnType<typeof useBranchFacts>;
  await show({ setup() { facts = useBranchFacts(); }, template: '<i />' }, { pinia });
  useTaskStore().replace([task]);
  await settle();
  expect(server.sent('GET /tasks/to-look-at')).toHaveLength(0);
  openWorkspace('one', ['/code/tally']);
  useOpenWorkspaceStore().state!.workspace.look_at = ['db/'];
  await settle();
  const note = (look?: LookFile[]) => notesOf(task, { now: 0, dependencies: [], look }).map((n) => `${n.tone}: ${n.text} (${n.title})`);
  expect(note(facts.lookOf('a'))).toEqual(['warn: 2 files to look at (A person looks at them before the work lands: db/1.sql, db/2.sql)']);
  expect(note(facts.lookOf('b'))).toEqual([]);
});
