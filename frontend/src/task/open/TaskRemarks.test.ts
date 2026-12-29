// What others say about a task, on the computer of the person whose task it is.
import { beforeEach, expect, it, vi } from 'vitest';
import { defineComponent, h } from 'vue';
import { alerts, control, field, fill, press, Refusal, serve, settle, show, stores, textIn, wordsOf, type Answers } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import type { Remark, TaskRecord } from '../../api/types';
import { useTaskStore } from '../../stores/tasks';
import { notesOf } from '../notes';
import OverviewTab from './OverviewTab.vue';

let pinia: ReturnType<typeof stores>;
let hidden = false;
beforeEach(() => {
  pinia = stores();
  hidden = false;
  vi.spyOn(document, 'hidden', 'get').mockImplementation(() => hidden);
});

const remark = (id: string, text: string, over: Partial<Remark> = {}): Remark => ({ id, person: 'bo', name: 'Bo', text, sent: new Date(Date.now() - 3_600_000).toISOString(), ...over });

async function open<Call extends string>(over: Partial<TaskRecord>, answers?: Answers<Call>) {
  const store = useTaskStore();
  const put = async (more: Partial<TaskRecord>) => { store.put(aTask({ status: 'waiting', turns: 1, ...over, ...more })); await settle(); };
  await put({});
  const server = serve({ 'POST /tasks/t1/remarks': null, 'POST /tasks/t1/remarks/read': null }, answers);
  await show(defineComponent(() => () => h(OverviewTab, { task: store.find('t1') as TaskRecord, events: [], usage: [] })), { pinia });
  return { server, put };
}
/** Who said something, whether it is new, what it is, and what can be done with it. */
const said = () => [...document.querySelectorAll('.thread li')].map((li) => [
  li.querySelector('strong')!.textContent, ...(li.querySelector('.thread__new') ? ['New'] : []), wordsOf(li.querySelector('.markdown-text')!),
  ...[...li.querySelectorAll('button')].map((b) => `[${wordsOf(b)}]`),
].join(' '));

it('shows what others say, and says that it was read once somebody can see it', async () => {
  hidden = true;
  const { server, put } = await open({ remarks: [remark('1', 'Does it read **tabs**?', { unread: true })] });
  expect(said()).toEqual(['Bo Does it read tabs? [Pass on to the agent]']);
  expect(server.sent('POST /tasks/t1/remarks/read')).toHaveLength(0);

  hidden = false;
  document.dispatchEvent(new Event('visibilitychange'));
  await settle();
  expect(server.sent('POST /tasks/t1/remarks/read')).toHaveLength(1);
  // The mark stays while the task is open.
  await put({ remarks: [remark('1', 'Does it read **tabs**?')] });
  expect(said()[0]).toBe('Bo New Does it read tabs? [Pass on to the agent]');

  await put({ remarks: [remark('1', 'Does it read **tabs**?'), remark('2', 'And spaces?', { unread: true })] });
  expect(server.sent('POST /tasks/t1/remarks/read')).toHaveLength(2);
  expect(said()[1]).toContain('New');
});

it('sends an answer to the others, and keeps one that was not sent', async () => {
  let refuses = true;
  const { server, put } = await open({ remarks: [remark('1', 'Does it read tabs?')] }, {
    'POST /tasks/t1/remarks': () => (refuses ? new Refusal(500, 'The task could not be saved.') : null),
  });
  expect(server.sent('POST /tasks/t1/remarks/read')).toHaveLength(0);
  const others = control('Send', document.querySelector('.thread')!);
  expect(others).toHaveProperty('disabled', true);
  await fill(field('Answer to the others'), 'Both.');
  await press('Send', document.querySelector('.thread')!);
  expect(alerts()).toEqual(['The message was not sent. The task could not be saved.']);
  expect(textIn(field('Answer to the others'))).toBe('Both.');
  refuses = false;
  await press('Send', document.querySelector('.thread')!);
  expect(server.sent('POST /tasks/t1/remarks')).toEqual([{ text: 'Both.' }, { text: 'Both.' }]);
  expect(textIn(field('Answer to the others'))).toBe('');
  await put({ remarks: [remark('1', 'Does it read tabs?'), remark('2', 'Both.', { person: undefined, name: undefined })] });
  // There is nothing to pass on of what one says oneself.
  expect(said()[1]).toBe('You Both.');
});

it('passes on what the agent should know, beside what is written already', async () => {
  const { server } = await open({ status: 'in_progress', remarks: [remark('1', 'Does it read tabs?\n\nI think it has to.')] });
  await fill(field('Message to the agent'), 'Look at this:');
  await press('Pass on to the agent');
  expect(textIn(field('Message to the agent'))).toBe('Look at this:\n\nBo writes about this task:\n\n> Does it read tabs?\n>\n> I think it has to.');
  expect(field('Message to the agent').contains(document.activeElement)).toBe(true);
  // The person sends it, or not.
  expect(server.sent('POST /tasks/t1/feedback')).toEqual([]);
});

it('offers the field for the agent also where there was none', async () => {
  await open({ status: 'backlog', remarks: [remark('1', 'Not before Friday')] });
  expect(document.querySelector('[aria-label="Message to the agent"]')).toBeNull();
  await press('Pass on to the agent');
  expect(textIn(field('Message to the agent'))).toContain('> Not before Friday');
  document.body.replaceChildren();
  await open({ status: 'cancelled', remarks: [remark('1', 'Why?')] });
  expect(said()).toEqual(['Bo Why?']);
});

it('shows the last of many, and the rest on request', async () => {
  await open({ remarks: Array.from({ length: 12 }, (_, i) => remark(`${i}`, `Number ${i}`)) });
  expect(said()).toHaveLength(5);
  expect(said()[4]).toContain('Number 11');
  await press('Show 7 earlier');
  expect(said()).toHaveLength(12);
  expect(document.body.textContent).not.toContain('earlier');
});

it('says on the card who has written', () => {
  const notes = (remarks: Remark[]) => notesOf(aTask({ remarks }), { now: Date.now(), dependencies: [] }).map((n) => n.text);
  expect(notes([remark('1', 'One', { unread: true }), remark('2', 'Two', { name: 'Chen', unread: true })])).toEqual(['Chen wrote about it']);
  expect(notes([remark('1', 'One')])).toEqual([]);
});
