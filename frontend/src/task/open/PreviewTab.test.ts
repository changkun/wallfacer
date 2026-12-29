// The app of a task, from the first proposal to its output in a message.
import { beforeEach, expect, it, vi } from 'vitest';
import { alerts, aWorkspace, control, FakeStream, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf, type Answers } from '../../../tests/page';
import { aTask } from '../../../tests/task';
import type { TaskEvent } from '../../api/types';
import type { AppProgram, PreviewProgram } from '../../api/types.gen';
import { FOLDER, usePreviews } from '../../preview/previews';
import { useToastStore } from '../../ui/toast';
import PreviewTab from './PreviewTab.vue';
import { useReplyStore } from './reply';

let pinia: ReturnType<typeof stores>;
/** The tab has put something into the message. */
const wrote = vi.fn();
beforeEach(() => { pinia = stores(); wrote.mockClear(); vi.stubGlobal('scrollTo', () => {}); });

const started = '2026-12-25T10:00:00Z';
const web: AppProgram = { name: 'web', folder: '/srv/app', within: 'frontend', prepare: 'npm ci', start: 'npm run dev', variables: '' };
const api: AppProgram = { name: 'api', folder: '/srv/app', within: '', prepare: '', start: 'make dev', variables: '.env' };
const at = (over: Partial<PreviewProgram> = {}): PreviewProgram => ({ name: 'web', phase: 'running', address: 'http://localhost:4100/', framed: true, ...over });
const runs = (of: string, ...programs: PreviewProgram[]) => { usePreviews().all = [{ of, started_at: started, programs }]; };

/** Opens the tab. What is saved for the workspace is there afterwards. */
async function open<Call extends string>(programs: AppProgram[], answers?: Answers<Call>, events: TaskEvent[] = [], folders = ['/srv/app']) {
  const state = () => { const w = aWorkspace('one', folders); return { ...w, workspace: { ...w.workspace, programs } }; };
  openWorkspace('one', folders, state());
  const server = serve({
    'GET /': state,
    'PUT /api/workspaces/one': (body: { programs: AppProgram[] }) => { programs = body.programs; return state().workspace; },
    'POST /previews/t1': { status: 'starting' }, 'DELETE /previews/t1': { status: 'ok' }, 'POST /previews/folder': { status: 'starting' },
  }, answers);
  await show(PreviewTab, { pinia, props: { task: aTask({ status: 'waiting', worktree_paths: { '/srv/app': '/copy' } }), events, onWrite: wrote } });
  return server;
}
const says = () => wordsOf(document.body);
/** The programs on the page, each with where and how it runs. */
const commands = () => [...document.querySelectorAll('.programs li')].map((li) => [...li.querySelectorAll('strong, span, code')].map((e) => e.textContent).join(' '));
const frame = () => document.querySelector('iframe');
const output = () => document.querySelector('pre')?.textContent;
const stream = () => FakeStream.of('/previews/');
const toasts = () => useToastStore().toasts.map((t) => t.message);

it('takes what the repository says with one press, and starts it', async () => {
  const server = await open([], { 'GET /previews/proposals': { programs: [{ program: web, file: 'frontend/package.json' }] } });
  expect(commands()).toEqual(['in app/frontend from frontend/package.json First npm ci Then npm run dev']);
  await press('Start like this');
  expect(server.calls.filter((c) => !c.call.startsWith('GET')).map((c) => [c.call, c.body])).toEqual([
    ['PUT /api/workspaces/one', { programs: [web] }], ['POST /previews/t1', { prepare: false }],
  ]);
  expect(says()).toContain('With the change');
});

it('takes one line where the repository says nothing', async () => {
  const server = await open([], { 'GET /previews/proposals': { programs: [] } });
  expect(says()).toContain('Nothing in the repository says how the app starts');
  await press('Say how it starts…');
  await fill(field('Start with'), ' ./serve {port} ');
  await press('Start');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ programs: [{ name: 'app', folder: '/srv/app', within: '', prepare: '', start: './serve {port}', variables: '' }] }]);
  expect(server.sent('POST /previews/t1')).toHaveLength(1);
});

it('starts nothing when the programs were not saved, and shows which one is wrong', async () => {
  const server = await open([], {
    'GET /previews/proposals': { programs: [{ program: web, file: 'frontend/package.json' }] },
    'PUT /api/workspaces/one': new Refusal(422, 'Each program needs a command that starts it.', 'program_without_command', { program: 1 }),
  });
  await press('Something else');
  expect((field('Before that') as HTMLInputElement).value).toBe('npm ci');
  await press('Another program');
  expect([...document.querySelectorAll('fieldset')].map((f) => (field('Name', f) as HTMLInputElement).value)).toEqual(['web', 'app']);
  await press('Start');
  expect(alerts()).toEqual(['The change was not saved. Each program needs a command that starts it.']);
  expect([...document.querySelectorAll('fieldset')].map((f) => f.classList.contains('is-wrong'))).toEqual([false, true]);
  expect(server.sent('POST /previews/t1')).toEqual([]);
  await press('Remove app');
  expect(document.querySelectorAll('fieldset')).toHaveLength(1);
});

it('says what would run, and starts it by a press only', async () => {
  const server = await open([web, api]);
  expect(commands()).toEqual(['web in app/frontend First npm ci Then npm run dev', 'api in app with the variables of .env make dev']);
  expect(server.sent('POST /previews/t1')).toEqual([]);
  await press('Start');
  expect(server.sent('POST /previews/t1')).toEqual([{ prepare: false }]);
});

it('names the apps that run when no more can be started', async () => {
  await open([web], { 'POST /previews/t1': new Refusal(409, 'Only 6 previews can run at the same time.', 'previews_too_many', { running: ['Dark mode', 'The folder of app'] }) });
  await press('Start');
  expect(toasts()).toEqual(['The app was not started. Only 6 previews can run at the same time. Running: Dark mode, The folder of app.']);
});

it('shows the page once it answers, and the output until then', async () => {
  await open([web]);
  runs('t1', at({ phase: 'preparing', address: undefined }));
  await settle();
  expect(says()).toContain('Being prepared');
  expect(frame()).toBeNull();
  stream().print('$ npm ci\n');
  await vi.waitFor(() => expect(output()).toBe('$ npm ci\n'));
  runs('t1', at());
  await settle();
  expect(frame()!.getAttribute('src')).toBe('http://localhost:4100/');
  expect(frame()!.getAttribute('sandbox')).not.toContain('top-navigation');
  expect(control(/localhost:4100/).getAttribute('href')).toBe('http://localhost:4100/');
  expect(output()).toBeUndefined();
  await press('Output');
  stream().print('$ npm run dev\n');
  await vi.waitFor(() => expect(output()).toBe('$ npm run dev\n'));
});

it('loads the page again, and shows it as wide as a phone', async () => {
  await open([web]);
  runs('t1', at());
  await settle();
  const before = frame();
  await press('Load the page again');
  expect(frame()).not.toBe(before);
  await press('Phone');
  expect(frame()!.classList.contains('app-page--phone')).toBe(true);
});

it('offers a page that cannot be shown inside another one in a tab', async () => {
  await open([web]);
  runs('t1', at({ framed: false }));
  await settle();
  expect(frame()).toBeNull();
  expect(control('Open it in a tab').getAttribute('href')).toBe('http://localhost:4100/');
});

it('goes from the page of one program to that of another', async () => {
  await open([web, api]);
  runs('t1', at(), at({ name: 'api', address: 'http://localhost:4200/' }));
  await settle();
  await press('Page of the program');
  await press('api');
  expect(frame()!.getAttribute('src')).toBe('http://localhost:4200/');
});

it('says why a program ended, and puts the end of its output into the message', async () => {
  const server = await open([web, api]);
  useReplyStore().write('t1', 'Please look at this.');
  runs('t1', at(), at({ name: 'api', phase: 'ended', address: undefined, end: 'itself', code: 2 }));
  await settle();
  expect(says()).toContain('api: Ended with code 2');
  expect(frame()).not.toBeNull(); // that of the other one
  expect(stream().url).toBe('/previews/t1/output?program=api');
  stream().print(`${'x'.repeat(5000)}\nimport \`\`\`x\`\`\`\nError: no such module\n`);
  stream().end();
  await vi.waitFor(() => expect(output()).toContain('no such module'));
  await press('Tell the agent');
  expect(wrote).toHaveBeenCalledTimes(1);
  expect(useReplyStore().of('t1').text).toBe('Please look at this.\n\nI ran the app with your changes, and it ended after this:\n\n````\nimport ```x```\nError: no such module\n````');
  expect(server.sent('POST /tasks/t1/feedback')).toEqual([]);
  await press('Start again');
  expect(server.sent('POST /previews/t1')).toEqual([{ prepare: false }]);
});

it('follows the output of the new start', async () => {
  await open([web]);
  runs('t1', at({ phase: 'ended', address: undefined, end: 'not_started' }));
  await settle();
  expect(says()).toContain('Could not be started');
  stream().print('old');
  stream().end();
  await vi.waitFor(() => expect(output()).toBe('old'));
  usePreviews().all = [{ of: 't1', started_at: '2026-12-25T11:00:00Z', programs: [at({ phase: 'starting', address: undefined })] }];
  await settle();
  expect(output()).toBe('Nothing printed yet.');
  stream().print('new');
  await vi.waitFor(() => expect(output()).toBe('new'));
});

it('prepares again and stops when it is told to', async () => {
  const server = await open([web]);
  runs('t1', at());
  await settle();
  await press('More for the app');
  await press(/^Prepare and start again/);
  expect(server.sent('POST /previews/t1')).toEqual([{ prepare: true }]);
  await press('Stop');
  expect(server.sent('DELETE /previews/t1')).toHaveLength(1);
});

it('compares with the folder of the person', async () => {
  const server = await open([web]);
  runs('t1', at());
  await settle();
  await press('Without it');
  expect(says()).toContain('From your own folder, as it is now');
  expect(commands()).toEqual(['in app/frontend npm run dev']); // it is the person who prepares their folder
  await press('Start');
  expect(server.sent('POST /previews/folder')).toEqual([{ prepare: false }]);
  usePreviews().all.push({ of: FOLDER, started_at: started, programs: [at({ address: 'http://localhost:4300/' })] });
  await settle();
  expect(frame()!.getAttribute('src')).toBe('http://localhost:4300/');
  await press('Output');
  stream().print('listens');
  await vi.waitFor(() => expect(output()).toBe('listens'));
  expect(() => control('Tell the agent')).toThrow(); // it is not about the task
  await press('With the change');
  expect(frame()!.getAttribute('src')).toBe('http://localhost:4100/');
});

it('says that the agent has worked on it since', async () => {
  const stopped = (created_at: string) => ({ id: 1, task_id: 't1', event_type: 'state_change', data: { from: 'in_progress', to: 'waiting' }, created_at }) as unknown as TaskEvent;
  await open([web], {}, [stopped('2026-12-25T09:00:00Z')]);
  runs('t1', at());
  await settle();
  expect(says()).not.toContain('has worked on it');
  document.body.innerHTML = '';
  const server = await open([web], {}, [stopped('2026-12-25T10:30:00Z')]);
  runs('t1', at());
  await settle();
  expect(says()).toContain('The agent has worked on it since the start.');
  await press('Start it again');
  expect(server.sent('POST /previews/t1')).toEqual([{ prepare: false }]);
});

it('changes how the app starts, in a folder of several', async () => {
  const server = await open([web], {}, [], ['/srv/app', '/srv/site']);
  await press('Change…');
  await press('Folder of the workspace');
  await press(/^site/);
  await fill(field('Folder below it'), 'public');
  await press('Save');
  expect(server.sent('PUT /api/workspaces/one')).toEqual([{ programs: [{ ...web, folder: '/srv/site', within: 'public' }] }]);
  expect(server.sent('POST /previews/t1')).toEqual([]);
  expect(commands()).toEqual(['in site/public First npm ci Then npm run dev']);
});
