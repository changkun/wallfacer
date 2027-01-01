import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Component } from 'vue';
import type { GraphNode, Project, SpecNode } from '../api/types';
import { GLYPH_COLOR } from '../lib/labels';
import { useChatStore } from '../chat/chats';
import { useChatWindowStore } from '../chat/chatWindow';
import { useProjectsStore } from '../projects/projects';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { notText, theText } from '../../tests/files';
import { atFoot, fieldAtFoot, withFoot } from '../../tests/foot';
import { alerts, connection, control, FakeStream, field, fill, gone, key, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers, type Said } from '../../tests/page';
import { aSpec, aTree } from '../../tests/specs';
import { aPage, aPull, work } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import { routes } from '../router';
import Topbar from '../shell/Topbar.vue';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import PlanPage from './PlanPage.vue';
import type { PlanView } from './view';

const mermaid = vi.hoisted(() => ({ enhanceMermaid: vi.fn(), watchThemeReinit: vi.fn() }));
vi.mock('../ui/diagram/diagrams', () => mermaid);

const Page = { components: { PlanPage, ConfirmDialog, Toaster }, template: '<PlanPage /><ConfirmDialog /><Toaster />' };
const UnderBar = { components: { Page, Topbar }, template: '<Topbar /><Page />' };
const WS = '/home/ada/shop';
const LIB = '/home/ada/lib';
const HEADER = '---\ntitle: x\nstatus: drafted\n---\n\n';
const TRANSITION = 'POST /specs/transition';

let pinia: ReturnType<typeof stores>;
let server: ReturnType<typeof serve>;
let files: Record<string, string | Refusal>;
beforeEach(() => {
  // A date of another year is written with its year.
  vi.useFakeTimers({ toFake: ['Date'], now: Date.parse('2026-12-28T10:00:00Z') });
  localStorage.setItem('wallfacer-spec-expanded', JSON.stringify(['__track__other', `${WS}__track__other`, `${LIB}__track__other`]));
  pinia = stores();
  mermaid.enhanceMermaid.mockClear();
  files = {};
});

/** Opens the plan on these specs, with a server that knows them. */
async function open<Call extends string>(folders: Record<string, SpecNode[]>, at = '/plan', more?: Answers<Call>, roadmaps: string[] = [], shown: Component = Page) {
  server = serve({
    'GET /specs/tree': aTree(folders, roadmaps),
    'GET /comments': { threads: [] },
    'GET /graph': { nodes: [], edges: [], blocked: [] },
    'GET /specs/stale-candidates': { candidates: [] },
    'GET /explorer/task-prompts': [],
    'GET /explorer/file': (_b: never, url: URL) => {
      const path = `${url.searchParams.get('workspace')}/${url.searchParams.get('spec')}`;
      const file = files[path] ?? `${HEADER}# x\n\nThe text of ${path}.\n`;
      return typeof file === 'string' ? theText(file) : file;
    },
    'GET /api/me': null,
    'GET /shipping': aPage({ repositories: [] }),
  }, more);
  openWorkspace('one', Object.keys(folders));
  useTaskStore().replace([]);
  return show(shown, { pinia, at });
}
const page = () => document.querySelector('[data-plan-pane]')!;
const heading = () => document.querySelector('[data-plan-pane] h1, [data-plan-pane] main > h2')?.textContent;
const text = () => page().textContent!.replace(/\s+/g, ' ');
// Of the specs; a group of them has a row too.
const rows = () => [...document.querySelectorAll<HTMLElement>('[role="treeitem"][aria-level="2"]')];
const names = () => rows().map((r) => r.querySelector('.tree__name')!.textContent);
const row = (name: string) => {
  const found = rows().find((r) => r.textContent!.includes(name));
  if (!found) throw new Error(`no row ${name} in ${rows().map((r) => r.textContent!.trim()).join(' | ')}`);
  return found;
};
/** What is known of the spec that is open, behind More, by its names. */
async function facts() {
  if (!document.querySelector('.facts')) await press('More', page());
  return new Map([...document.querySelectorAll('.facts > dt')].map((dt) => [dt.textContent, textsIn(dt.nextElementSibling!)]));
}
/** The line below the title: the status, what the matter is, and what can be done. */
const line = () => textsIn(document.querySelector('.state-line')!);
async function inMenu(name: string | RegExp) {
  await press('More actions');
  await press(name, document.querySelector('[role="menu"]')!);
}
const dialog = () => document.querySelector('[role="dialog"], [role="alertdialog"]')!;
/** Chooses one of the values of a select, by its name. */
async function choose(line: string, option: string) {
  document.querySelector<HTMLElement>(`[role="combobox"][aria-label="${line}"]`)!.click();
  await settle();
  await press(option, document.querySelector('[role="listbox"]')!);
}

describe('the address and what is open', () => {
  it('a row opens its spec and puts it in the address', async () => {
    const { router } = await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] });
    row('Alpha').click();
    await settle();
    expect(router.currentRoute.value.query).toEqual({ spec: 'specs/a.md' });
    expect(heading()).toBe('Alpha');
    expect(text()).toContain(`The text of ${WS}/specs/a.md`);
  });

  it('two folders with the same path have a spec each', async () => {
    const { router } = await open({
      [WS]: [aSpec('specs/a.md', { title: 'Shop spec' })],
      [LIB]: [aSpec('specs/a.md', { title: 'Lib spec' })],
    });
    row('Lib spec').click();
    await settle();
    expect(router.currentRoute.value.query).toEqual({ spec: 'specs/a.md', folder: LIB });
    expect(heading()).toBe('Lib spec');
    expect(text()).toContain(`The text of ${LIB}/specs/a.md`);
    expect(rows().filter((r) => r.getAttribute('aria-selected') === 'true' || r.getAttribute('aria-current'))).toHaveLength(1);

    row('Shop spec').click();
    await settle();
    expect(heading()).toBe('Shop spec');
    router.back();
    await settle();
    expect(heading()).toBe('Lib spec');
  });

  it('an address with only a path still opens the spec', async () => {
    await open({ [WS]: [], [LIB]: [aSpec('specs/a.md', { title: 'Lib spec' })] }, '/plan?spec=specs/a.md');
    expect(heading()).toBe('Lib spec');
    expect(text()).toContain(`The text of ${LIB}/specs/a.md`);
  });

  it('an address from before the query still opens the spec', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] }, '/plan#spec/specs%2Fa.md');
    expect(heading()).toBe('Alpha');
  });

  it('each folder has its own roadmap', async () => {
    await open({ [WS]: [aSpec('specs/a.md')], [LIB]: [aSpec('specs/a.md')] }, '/plan', {}, [WS, LIB]);
    const roadmaps = [...document.querySelectorAll<HTMLElement>('aside button')].filter((b) => b.textContent!.trim() === 'Roadmap');
    expect(roadmaps).toHaveLength(2);
    roadmaps[1].click();
    await settle();
    expect(text()).toContain(`The text of ${LIB}/specs/README.md`);
    expect(text()).toMatch(/Roadmap ?lib/);
  });

  it('two folders of one name are told apart, in the list and on the page', async () => {
    const other = '/home/bo/shop';
    await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })], [other]: [aSpec('specs/a.md', { title: 'Alpha' })] }, `/plan?spec=specs/a.md&folder=${other}`);
    expect([...document.querySelectorAll('aside h2')].map((h) => h.textContent!.trim())).toEqual(['ada/shop', 'bo/shop']);
    expect((await facts()).get('Folder')).toBe('bo/shop');
  });

  it('the page names the folder also when the others of the workspace have no specs', async () => {
    const at = '/plan?spec=specs/a.md';
    const specs = { [WS]: [aSpec('specs/a.md')], [LIB]: [] };
    await open(specs, at, { 'GET /specs/tree': aTree({ [WS]: specs[WS] }) });
    expect((await facts()).get('Folder')).toBe('shop');
    document.body.innerHTML = '';
    await open({ [WS]: specs[WS] }, at);
    expect((await facts()).has('Folder')).toBe(false);
  });

  it('a link in the text to another spec opens it here', async () => {
    files[`${WS}/specs/local/a.md`] = `${HEADER}See [the other](../b.md) and [the web](https://example.com/).\n`;
    const { router } = await open({ [WS]: [aSpec('specs/local/a.md'), aSpec('specs/b.md', { title: 'Beta' })] }, '/plan?spec=specs/local/a.md');
    await press('the other');
    expect(router.currentRoute.value.query.spec).toBe('specs/b.md');
    expect(heading()).toBe('Beta');
  });

  it('a link to an archived spec opens it here, and so does one in its text', async () => {
    files[`${WS}/specs/README.md`] = 'See [the old one](.archive/local/a.md).\n';
    files[`${WS}/specs/local/a.md`] = `${HEADER}Replaced by [the new one](../../b.md).\n`;
    const { router } = await open({ [WS]: [aSpec('specs/local/a.md', { title: 'Alpha', status: 'archived' }), aSpec('specs/b.md', { title: 'Beta' })] }, '/plan?spec=specs/README.md', {}, [WS]);
    await press('the old one');
    expect(router.currentRoute.value.query.spec).toBe('specs/local/a.md');
    expect(heading()).toBe('Alpha');
    await press('the new one');
    expect(router.currentRoute.value.query.spec).toBe('specs/b.md');
    expect(heading()).toBe('Beta');
  });

  it('looking at the prompt of a task asks the chat for nothing', async () => {
    const task = aTask({ id: 't1', title: 'Tidy up', prompt: 'Remove what is **unused**.' });
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan', {
      'GET /explorer/task-prompts': [{ task_id: 't1', title: 'Tidy up', status: 'backlog' }], 'GET /tasks/t1': task,
    });
    useTaskStore().tasks = [task];
    await settle();
    await press(/^Tasks/);
    await press(/^Tidy up\s*Backlog$/);
    expect(heading()).toBe('Tidy up');
    expect(page().querySelector('strong')?.textContent).toBe('unused');
    expect(server.calls.filter((c) => !c.call.startsWith('GET'))).toEqual([]);
    expect(line()).toBe('Backlog Open');
    expect(control('Open task').getAttribute('href')).toBe('/board?task=t1');
  });

  it('says when the task of a prompt is gone', async () => {
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan?task=gone', { 'GET /tasks/gone': new Refusal(404, 'no', 'not_found') });
    expect(text()).toContain('This task no longer exists.');
  });

  it('follows a spec that another page has asked for', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] });
    useSpecStore().focusSpec('specs/a.md');
    await settle();
    expect(heading()).toBe('Alpha');
  });
});

describe('the text', () => {
  it('leaves out the header and the title that the page shows', async () => {
    files[`${WS}/specs/a.md`] = `${HEADER}# Alpha\n\n---\n\nWords.\n`;
    await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] }, '/plan?spec=specs/a.md');
    expect(document.querySelectorAll('[data-plan-pane] h1')).toHaveLength(1);
    expect(text()).not.toContain('status:');
    expect(page().querySelector('hr')).toBeNull();
  });

  it('draws its diagrams once, when it is shown and when the file changes', async () => {
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan?spec=specs/a.md');
    expect(mermaid.enhanceMermaid).toHaveBeenCalledTimes(1);
    files[`${WS}/specs/a.md`] = `${HEADER}Now new.\n`;
    FakeStream.of('/explorer/file/stream').send('changed', {});
    await settle();
    expect(text()).toContain('Now new.');
    expect(mermaid.enhanceMermaid).toHaveBeenCalledTimes(2);
  });

  it('offers its contents only when there is something to jump to', async () => {
    files[`${WS}/specs/a.md`] = `${HEADER}Words.\n\n## Only one\n`;
    files[`${WS}/specs/b.md`] = `${HEADER}Words.\n\n## One\n\n## Two\n`;
    const { router } = await open({ [WS]: [aSpec('specs/a.md'), aSpec('specs/b.md')] }, '/plan?spec=specs/a.md');
    expect(() => control('Contents')).toThrow();
    await router.push('/plan?spec=specs/b.md');
    await settle();
    await press('Contents');
    expect(textsIn(document.querySelector('nav[aria-label="Contents"]')!)).toBe('One Two');
  });

  it('has its contents beside it where there is room, until they are hidden for good', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1000);
    files[`${WS}/specs/a.md`] = `${HEADER}Words.\n\n## One\n\n## Two\n`;
    files[`${WS}/specs/b.md`] = `${HEADER}Words.\n\n## One\n\n## Two\n`;
    const { router } = await open({ [WS]: [aSpec('specs/a.md'), aSpec('specs/b.md')] }, '/plan?spec=specs/a.md');
    const contents = () => document.querySelector('nav[aria-label="Contents"]')?.textContent;
    expect(contents()).toBe('OneTwo');
    await press('Hide this column');
    await router.push('/plan?spec=specs/b.md');
    await settle();
    expect(contents()).toBeUndefined();
    await press('Contents');
    expect(contents()).toBe('OneTwo');
    vi.restoreAllMocks();
  });

  it('says what is wrong when the file is gone', async () => {
    files[`${WS}/specs/gone.md`] = new Refusal(404, 'This file or folder no longer exists. Reload the list.', 'file_not_found');
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan?spec=specs/gone.md');
    expect(alerts()[0]).toContain('The spec could not be opened. File not found.');
    expect(alerts()[0]).not.toContain('Reload the list');
  });

  it('a file that is no text says so', async () => {
    await open({ [WS]: [] }, '/plan?spec=specs/wide.md', { 'GET /explorer/file': notText(2048) });
    expect(alerts()[0]).toContain('The spec could not be opened. This is not a text file.');
    expect(text()).not.toContain('object');
  });

  it('shows a text that is JSON as it is', async () => {
    files[`${WS}/specs/hours.md`] = '{"hours": 12}';
    await open({ [WS]: [aSpec('specs/hours.md')] }, '/plan?spec=specs/hours.md');
    expect(text()).toContain('{"hours": 12}');
  });

  it('shows a file whose header the server cannot read, and says so', async () => {
    files[`${WS}/specs/bad.md`] = '---\ntitle: a: [b\n---\n\ntext\n';
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan?spec=specs/bad.md');
    expect(alerts()[0]).toContain('This spec has an invalid header');
    expect(() => control(/^Comments/)).toThrow(); // its lines are not those of the file
    expect(text()).toContain('title: a: [b');
  });
});

describe('what comes next', () => {
  const at = '/plan?spec=specs/a.md';
  const one = (header: Parameters<typeof aSpec>[1], node: Parameters<typeof aSpec>[2] = {}) => ({ [WS]: [aSpec('specs/a.md', { title: 'Alpha', ...header }, node)] });

  it('is said in one line with the status, and the text follows', async () => {
    await open(one({ status: 'drafted', depends_on: ['specs/b.md'], affects: ['src/cart.ts'], author: 'ada', created: '2026-12-01', updated: '2026-12-02' }), at);
    expect(line()).toBe('Drafted Validate More');
    expect(document.querySelector('.facts')).toBeNull();
    expect([...(await facts())]).toEqual([
      ['File', 'specs/a.md'], ['Type', 'Implementation'], ['Effort', 'Small'], ['Depends on', 'specs/b.md Not found'], ['Affects', 'src/cart.ts'], ['Written', 'by ada on Dec 1, changed on Dec 2'],
    ]);
    await press('More', page());
    expect(document.querySelector('.facts')).toBeNull();
  });

  it('a draft is validated, in its folder', async () => {
    await open(one({ status: 'drafted' }), at, { [TRANSITION]: {} });
    server.answers({ 'GET /specs/tree': aTree(one({ status: 'validated' }, { dispatchable: true })) });
    await press('Validate');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'validate', workspace: WS, path: 'specs/a.md' }]);
    expect(control('Dispatch')).toBeTruthy();
  });

  it('says what a vague one lacks, and leaves the chat to the button of the bar', async () => {
    await open(one({ status: 'vague' }), at);
    expect(line()).toBe('Vague Describe what to build and how to test it. More');
    expect(() => control(/chat/i)).toThrow();
  });

  it('says nothing is missing from a vague one while an agent writes', async () => {
    await open(one({ status: 'vague' }), at, { 'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: 'c1' } });
    await vi.waitFor(() => expect(useChatStore().busy).toBe('c1'));
    await settle();
    expect(line()).toBe('Vague More');
  });

  it('says why a spec was not validated', async () => {
    await open(one({ status: 'drafted' }), at, { [TRANSITION]: new Refusal(409, 'The spec has no title.') });
    await press('Validate');
    expect(alerts().join()).toContain('The spec was not validated. The spec has no title.');
  });

  it('names what a spec depends on that is not there', async () => {
    await open(one({ status: 'drafted' }), at, { [TRANSITION]: new Refusal(422, 'A file is not found.', 'spec_dependency_missing', { missing: ['b.md', 'c.md'] }) });
    await press('Validate');
    expect(alerts().join()).toContain('The spec was not validated. A file is not found. (b.md, c.md)');
  });

  it('dispatches only what the server says can be dispatched', async () => {
    await open(one({ status: 'validated' }, { dispatchable: false, is_leaf: false }), at);
    expect(() => control('Dispatch')).toThrow();
  });

  it('has the next step at the foot of a phone', async () => {
    windowIs(390);
    await open(one({ status: 'validated' }, { dispatchable: true }), at, undefined, [], withFoot(Page));
    expect(wordsOf(atFoot()[0])).toBe('Dispatch');
  });

  it('names the specs that should come first, before it dispatches', async () => {
    await open({
      [WS]: [aSpec('specs/a.md', { title: 'Alpha', status: 'validated', depends_on: ['specs/b.md'] }, { dispatchable: true, blocked_by: ['specs/b.md'] }), aSpec('specs/b.md', { title: 'Beta' })],
    }, at, { [TRANSITION]: { dispatched: [{ spec_path: 'specs/a.md', task_id: 't9' }], errors: [] } });
    expect(line()).toBe('Validated Depends on “Beta”, not complete and not dispatched. Dispatch More');
    await press('Dispatch');
    expect(dialog().textContent).toContain('It depends on “Beta”');
    await press('Dispatch anyway');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'dispatch', workspace: WS, paths: ['specs/a.md'], run: false }]);
  });

  it('tells which specs were refused by their titles', async () => {
    await open(one({ status: 'validated' }, { dispatchable: true }), at, {
      [TRANSITION]: new Refusal(400, 'No spec was dispatched.', 'specs_refused', { errors: [{ spec_path: 'specs/a.md', code: 'spec_dependency_missing', message: 'A file is not found.', missing: ['b.md'] }] }),
    });
    await press('Dispatch');
    await press('Dispatch', dialog());
    expect(dialog().textContent).toContain('Alpha');
    expect(dialog().textContent).toContain('A file is not found. (b.md)');
    expect(document.body.textContent).not.toContain('spec_dependency_missing');
  });

  it('a dispatched spec leads to its task, and can be taken back', async () => {
    const task = aTask({ id: 't1', title: 'Build it', status: 'in_progress' });
    await open(one({ status: 'validated', dispatched_task_id: 't1' }), at, { 'GET /tasks/t1': task, [TRANSITION]: {} });
    useTaskStore().tasks = [task];
    await settle();
    expect(line()).toBe('Validated Task: running Open task More');
    await facts();
    expect(control('Build it').getAttribute('href')).toBe('/board?task=t1');
    await inMenu('Undispatch');
    expect(dialog().textContent).toContain('This cancels its task');
    await press('Cancel task');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'undispatch', workspace: WS, paths: ['specs/a.md'] }]);
  });

  it('a dispatched spec shows the open pull request of its task', async () => {
    const task = aTask({ id: 't1', title: 'Build it', status: 'waiting', branch_name: 'task/1' });
    await open(one({ status: 'validated', dispatched_task_id: 't1' }), at, {
      'GET /tasks/t1': task,
      'GET /shipping': aPage({ coming: [work('t1', { pull: aPull({ number: 7, title: 'Export', url: 'https://github.com/a/b/pull/7', draft: true }) })] }),
    });
    await facts();
    expect(control(/^#7/).getAttribute('href')).toBe('https://github.com/a/b/pull/7');
    expect(server.calls.some((c) => c.call.endsWith('/pr'))).toBe(false);
  });

  it('a spec whose work is merged shows the pull request through which it was', async () => {
    const url = 'https://github.com/a/b/pull/7';
    const task = aTask({ id: 't1', title: 'Build it', status: 'done', commit_hashes: { [WS]: 'c1' }, merges: [{ at: '2026-12-25T10:00:00Z', commits: { [WS]: 'c1' }, pulls: { [WS]: { id: 'P7', number: 7, url, merged: 'c1' } } }] });
    await open(one({ status: 'complete', dispatched_task_id: 't1' }), at, { 'GET /tasks/t1': task, 'GET /shipping': aPage({}) });
    await facts();
    expect(control('Pull request #7 on GitHub').getAttribute('href')).toBe(url);
  });

  it('pressing Validate twice asks once', async () => {
    await open(one({ status: 'drafted' }), at, { [TRANSITION]: {} });
    const button = control('Validate');
    button.click();
    button.click();
    await settle();
    expect(server.sent(TRANSITION)).toHaveLength(1);
  });

  it('a link to a deleted task can be cleared', async () => {
    await open(one({ status: 'validated', dispatched_task_id: 'gone' }), at, { 'GET /tasks/gone': new Refusal(404, 'no', 'not_found'), [TRANSITION]: {} });
    expect(line()).toBe('Validated Its task was deleted. Unlink More');
    expect(document.body.textContent).not.toContain('gone');
    await press('Unlink');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'undispatch', workspace: WS, paths: ['specs/a.md'] }]);
  });

  it('breaking a spec down asks first and then tells the chat', async () => {
    await open(one({ status: 'drafted' }), at);
    const say = vi.spyOn(useChatWindowStore(), 'say').mockImplementation(() => undefined as never);
    await inMenu('Break down');
    expect(say).not.toHaveBeenCalled();
    await press('Break down', dialog());
    expect(say).toHaveBeenCalledWith('/break-down');
  });

  it('an archived spec can only be read and unarchived', async () => {
    await open(one({ status: 'archived' }), at, { [TRANSITION]: {} });
    await press('More actions');
    expect(wordsOf(document.querySelector('[role="menu"]')!)).toBe('Unarchive');
    await press('Unarchive');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'unarchive', workspace: WS, path: 'specs/a.md' }]);
  });

  it.each(['vague', 'drafted', 'validated', 'testing', 'complete', 'stale'] as const)('a spec that is %s can be archived', async (status) => {
    await open(one({ status }), at, { [TRANSITION]: {} });
    await press('More actions');
    await press('Archive');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'archive', workspace: WS, path: 'specs/a.md' }]);
  });

  it('a refusal to archive names the spec that is in the way', async () => {
    await open({ [WS]: [
      aSpec('specs/a.md', { title: 'Alpha', status: 'validated' }, { is_leaf: false, children: ['specs/a/b.md'] }),
      aSpec('specs/a/b.md', { title: 'Beta', status: 'validated' }, { depth: 1 }),
    ] }, at, { [TRANSITION]: new Refusal(409, 'A task of this spec is still open.', 'spec_task_open', { spec_path: 'specs/a/b.md' }) });
    await press('More actions');
    await press('Archive');
    await press('Archive', dialog());
    expect(alerts().join()).toContain('The spec was not archived. “Beta”: A task of this spec is still open.');
  });

  it('a refusal to archive the spec itself does not name it', async () => {
    await open(one({ status: 'validated' }), at, { [TRANSITION]: new Refusal(409, 'A task of this spec is still open.', 'spec_task_open', { spec_path: 'specs/a.md' }) });
    await press('More actions');
    await press('Archive');
    expect(alerts().join()).toContain('The spec was not archived. A task of this spec is still open.');
  });

  it('archiving a spec with others under it names them', async () => {
    await open({ [WS]: [
      aSpec('specs/a.md', { title: 'Alpha', status: 'complete' }, { is_leaf: false, children: ['specs/a/b.md'] }),
      aSpec('specs/a/b.md', { title: 'Beta', status: 'complete' }, { depth: 1 }),
    ] }, at, { [TRANSITION]: {} });
    await inMenu('Archive');
    expect(dialog().textContent).toMatch(/1 sub-spec\?\s*“Beta”/);
    expect(server.sent(TRANSITION)).toEqual([]);
  });

  it('a spec whose code has changed is outdated, and has both answers', async () => {
    await open(one({ status: 'complete', affects: ['src/cart.ts'] }), at, {
      'GET /specs/stale-candidates': { candidates: [{ path: 'specs/a.md', files: ['src/cart.ts'], reason: '1 file has changed' }] }, [TRANSITION]: {},
    });
    expect(line()).toBe('Outdated Code changed Reopen Dismiss More');
    await press('More actions');
    expect(wordsOf(document.querySelector('[role="menu"]')!)).toBe('Archive');
    await press('Dismiss');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'dismiss-stale', workspace: WS, path: 'specs/a.md' }]);
  });

  it('what has changed in the code of a spec is one press away', async () => {
    const patch = 'diff --git a/src/cart.ts b/src/cart.ts\n--- a/src/cart.ts\n+++ b/src/cart.ts\n@@ -1 +1 @@\n-const most = 5;\n+const most = 50;\n';
    await open(one({ status: 'complete', affects: ['src/cart.ts'] }), at, {
      'GET /specs/stale-candidates': { candidates: [{ path: 'specs/a.md', files: ['src/cart.ts'], reason: '1 file has changed' }] },
      'GET /specs/changes': { patch, cut: true },
    });
    expect(server.calls.some((c) => c.call === 'GET /specs/changes')).toBe(false);
    await press('Code changed');
    expect(server.calls.find((c) => c.call === 'GET /specs/changes')!.query).toEqual({ workspace: WS, path: 'specs/a.md' });
    expect(textsIn(dialog())).toContain('Since Dec 2');
    expect(dialog().textContent).toContain('const most = 50;');
    expect(textsIn(dialog())).toContain('The rest is too large to show.');
    expect([...dialog().querySelectorAll('a')].map((a) => a.getAttribute('href'))).toEqual([`/files?file=${WS}/src/cart.ts`]);
    await press('Close');
    expect(dialog()).toBeNull();
  });

  it('work that no agent could check is completed by the person', async () => {
    await open(one({ status: 'testing', testing_pending: 'no model answered', dispatched_task_id: 't1' }), at, { 'GET /tasks/t1': aTask({ id: 't1', status: 'done' }), [TRANSITION]: {} });
    expect(line()).toBe('Testing The work could not be checked against the spec: no model answered Open task Complete More');
    await press('Complete');
    await press('Complete', dialog());
    expect(server.sent(TRANSITION)).toEqual([{ action: 'force-complete', workspace: WS, path: 'specs/a.md' }]);
  });

  it('a spec that somebody has found outdated has the same word, and is a draft with one press', async () => {
    await open(one({ status: 'stale' }), at, { [TRANSITION]: {} });
    expect(line()).toBe('Outdated Reopen More');
    await press('Reopen');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'unstale', workspace: WS, path: 'specs/a.md' }]);
    expect(document.body.textContent).not.toMatch(/stale/i);
  });

  it('a complete spec can be built again, as the refusal to dispatch it says', async () => {
    await open(one({ status: 'complete' }), at, { [TRANSITION]: {} });
    await inMenu(/^Reopen/);
    expect(server.sent(TRANSITION)).toEqual(['stale', 'unstale'].map((action) => ({ action, workspace: WS, path: 'specs/a.md' })));
  });

  it('everything that was missing is loaded when the server is back', async () => {
    let up = false;
    const whenUp = <T>(answer: T) => () => (up ? answer : gone());
    await open(one({ status: 'complete' }), at, {
      'GET /specs/tree': whenUp(aTree(one({ status: 'complete' }))),
      'GET /specs/stale-candidates': whenUp({ candidates: [{ path: 'specs/a.md', files: ['src/cart.ts'], reason: '1 file has changed' }] }),
    });
    await connection('away');
    expect(document.body.textContent).not.toContain('could not be loaded');
    expect(alerts()).toEqual([]);
    up = true;
    await connection('back');
    expect(rows()).toHaveLength(1);
    expect(line()).toContain('Code changed');
  });

  it('a document can get a spec header', async () => {
    await open(one({ doc: true }), at, { [TRANSITION]: {} });
    expect(text()).not.toContain('Drafted');
    await press('Add header');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'migrate', workspace: WS, path: 'specs/a.md' }]);
  });

  it('a dependency shows its title, and one that is missing says so', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { depends_on: ['specs/b.md', 'specs/none.md'] }), aSpec('specs/b.md', { title: 'Beta', status: 'complete' })] }, at);
    expect((await facts()).get('Depends on')).toBe('Complete Beta specs/none.md Not found');
    expect(control('Beta', page()).getAttribute('href')).toBe('/plan?spec=specs/b.md');
  });

  it('a dependency in another folder of the workspace leads there', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { depends_on: ['specs/b.md'] })], [LIB]: [aSpec('specs/b.md', { title: 'Beta' })] }, `/plan?spec=specs/a.md&folder=${WS}`);
    await facts();
    expect(control('Beta', page()).getAttribute('href')).toBe(`/plan?spec=specs/b.md&folder=${LIB}`);
  });
});

describe('the list', () => {
  const several = { [WS]: [
    aSpec('specs/a.md', { title: 'Alpha', status: 'validated' }, { dispatchable: true }),
    aSpec('specs/b.md', { title: 'Beta', status: 'complete' }),
    aSpec('specs/c.md', { title: 'Gamma', status: 'validated' }, { dispatchable: true }),
    aSpec('specs/d.md', { title: 'Delta', status: 'archived' }),
  ] };

  it('finds specs by their title, and says when there are none', async () => {
    await open(several);
    const field = document.querySelector<HTMLInputElement>('input[aria-label="Find a spec"]')!;
    await fill(field, 'gam');
    expect(names()).toEqual(['Gamma']);
    await fill(field, 'nothing like it');
    expect(rows()).toEqual([]);
    expect(document.querySelector('aside')!.textContent).toMatch(/No spec/);
    await press('Clear search');
    expect(rows().length).toBe(3);
  });

  it('shows the specs of one status, and the archived ones, as the person chooses', async () => {
    await open(several);
    expect(names()).toEqual(['Alpha', 'Beta', 'Gamma']);
    await choose('Status', 'Complete');
    expect(names()).toEqual(['Beta']);
    await choose('Status', 'Archived');
    expect(names()).toEqual(['Delta']);
    await choose('Status', 'Open');
    expect(names()).toEqual(['Alpha', 'Gamma']);
    await choose('Status', 'Testing');
    expect(document.querySelector('aside')!.textContent).toContain('No testing specs.');
    await choose('Status', 'All');
    expect(names()).toEqual(['Alpha', 'Beta', 'Gamma']);
  });

  it('is walked with the arrow keys, and Space selects', async () => {
    await open(several);
    row('Alpha').focus();
    await key(row('Alpha'), 'ArrowDown');
    expect(document.activeElement).toBe(row('Beta'));
    await key(row('Beta'), 'End');
    expect(document.activeElement).toBe(row('Gamma'));
    await key(row('Gamma'), ' ');
    expect(control('Dispatch 1')).toBeTruthy();
    await key(row('Alpha'), ' ', { shiftKey: true });
    expect(control('Dispatch 2')).toBeTruthy();
  });

  it('selects everything up to the row that is clicked with Shift', async () => {
    await open({ [WS]: ['a', 'b', 'c', 'd', 'e'].map((n) => aSpec(`specs/${n}.md`, { title: n }, { dispatchable: true })) });
    const box = (i: number) => rows()[i].querySelector('input')!;
    box(0).dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
    await settle();
    box(4).dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, shiftKey: true }));
    await settle();
    expect(control('Dispatch 5')).toBeTruthy();
  });

  it('leaves it to the browser to mark a box that is clicked, which would take the mark back otherwise', async () => {
    await open(several);
    const box = row('Alpha').querySelector('input')!;
    const click = new MouseEvent('click', { bubbles: true, cancelable: true });
    box.dispatchEvent(click);
    await settle();
    expect([click.defaultPrevented, box.checked, heading()]).toEqual([false, true, 'Next steps']);
    expect(control('Dispatch 1')).toBeTruthy();
  });

  it('stays when all specs are archived, so that they can be brought back', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha', status: 'archived' })] });
    await choose('Status', 'Archived');
    expect(row('Alpha')).toBeTruthy();
  });

  it('dispatches the selection with one request for each folder', async () => {
    await open({
      [WS]: [aSpec('specs/a.md', { title: 'Alpha' }, { dispatchable: true })],
      [LIB]: [aSpec('specs/a.md', { title: 'Omega' }, { dispatchable: true })],
    }, '/plan', { [TRANSITION]: { dispatched: [{ spec_path: 'specs/a.md', task_id: 't1' }], errors: [] } });
    await key(row('Alpha'), ' ');
    await key(row('Omega'), ' ');
    await press('Dispatch 2');
    await press('Dispatch', dialog());
    expect((server.sent(TRANSITION) as { workspace: string }[]).map((b) => b.workspace)).toEqual([WS, LIB]);
    expect(() => control('Dispatch 2')).toThrow();
  });

  it('is resized with the pointer and the keys within its limits, and folds away when drawn narrow', async () => {
    await open(several, '/plan', undefined, [], UnderBar);
    const edge = document.querySelector<HTMLElement>('[role="separator"]')!;
    const drag = async (by: number) => {
      edge.dispatchEvent(new PointerEvent('pointerdown', { clientX: 280, bubbles: true }));
      document.dispatchEvent(new PointerEvent('pointermove', { clientX: 280 + by, bubbles: true }));
      document.dispatchEvent(new PointerEvent('pointerup', { bubbles: true }));
      await settle();
      return edge.getAttribute('aria-valuenow');
    };
    expect(await drag(100)).toBe('380');
    expect(await drag(900)).toBe('520');
    expect(await drag(-350)).toBe('200');
    await key(edge, 'ArrowRight');
    expect(edge.getAttribute('aria-valuenow')).toBe('220');
    edge.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await settle();
    expect([edge.getAttribute('aria-valuenow'), localStorage.getItem('wallfacer-spec-sidebar-width')]).toEqual(['280', '280']);
    await drag(-200);
    expect(localStorage.getItem('wallfacer-spec-tree-collapsed')).toBe('1');
    expect(control('Show list').closest('.topbar')).toBeTruthy(); // the page has no row with a place for it
    await press('Show list');
    expect(localStorage.getItem('wallfacer-spec-tree-collapsed')).toBe('0');
    await press('Hide list');
    expect(control('Show list')).toBeTruthy();
  });

  it('follows the tree that the server streams', async () => {
    await open(several);
    FakeStream.of('/specs/stream').send('snapshot', aTree({ [WS]: [aSpec('specs/z.md', { title: 'Zeta' })] }));
    await settle();
    expect(names()).toEqual(['Zeta']);
  });
});

describe('how the list shows the specs', () => {
  const task = aTask({ id: 't1', title: 'Build it', status: 'in_progress' });
  const PLAN = [
    aSpec('specs/app/big.md', { title: 'Big', status: 'validated', updated: '2026-12-01' }, { is_leaf: false, children: ['specs/app/big/two.md', 'specs/app/big/one.md'] }),
    aSpec('specs/app/big/two.md', { title: 'Two', status: 'complete', updated: '2026-12-09' }, { depth: 1 }),
    aSpec('specs/app/big/one.md', { title: 'One', status: 'validated', updated: '2026-12-20', dispatched_task_id: 't1' }, { depth: 1 }),
    aSpec('specs/web/page.md', { title: 'Page', status: 'drafted', updated: '2026-12-15' }, { project: 'web' }),
    aSpec('specs/web/read.md', { title: 'Read me', status: '' as never, updated: '', doc: true }, { project: 'web' }),
  ];
  const start = async (view: Partial<PlanView> = {}, folders: Record<string, SpecNode[]> = { [WS]: PLAN }, at = '/plan', roadmaps: string[] = []) => {
    localStorage.setItem('wallfacer-spec-expanded', JSON.stringify(['__track__app', '__track__web', 'specs/app/big.md']));
    if (Object.keys(view).length) localStorage.setItem('wallfacer-display:plan', JSON.stringify(view));
    const tree = aTree(folders, roadmaps);
    tree.groups[0].progress = { 'specs/app/big.md': { Complete: 1, Total: 2 } };
    await open(folders, at, { 'GET /specs/tree': tree, 'GET /tasks/t1': task });
    useTaskStore().tasks = [task];
    await settle();
  };
  /** The heads of the groups with their numbers, and the specs, each as the list has them. */
  const lines = () => [...document.querySelectorAll('[role="treeitem"]')].map((r) => (r.querySelector('.group-name') ? wordsOf(r) : `- ${r.querySelector('.tree__name')!.textContent}`));
  const lineOf = (name: string) => [...document.querySelectorAll<HTMLElement>('[role="treeitem"]')].find((r) => r.querySelector('.tree__name, .group-name')?.textContent === name)!;
  const marks = (name: string) => [...lineOf(name).querySelectorAll('.marks time, .marks [title], .marks [aria-label]')].map((el) => el.getAttribute('aria-label') ?? el.textContent);

  it('stands in the folders at first, each spec below the one that it is a part of', async () => {
    await start();
    expect(lines()).toEqual(['app3', '- Big', '- Two', '- One', 'web2', '- Page', '- Read me']);
  });

  it('puts them into groups by their status, each by itself, and keeps what is folded', async () => {
    await start();
    await press('View');
    await choose('Group', 'Status');
    expect(lines()).toEqual(['Drafted1', '- Page', 'Validated2', '- Big', '- One', 'Complete1', '- Two', 'Documents1', '- Read me']);
    // The head of the group says the status.
    expect(marks('One')).toEqual(['Task: Build it, running']);
    lineOf('Validated').click();
    await settle();
    expect(lines()).toEqual(['Drafted1', '- Page', 'Validated2', 'Complete1', '- Two', 'Documents1', '- Read me']);
    await show(Page, { pinia, at: '/plan' });
    expect(lines().slice(-7)).toEqual(['Drafted1', '- Page', 'Validated2', 'Complete1', '- Two', 'Documents1', '- Read me']);
  });

  it('puts them into groups by their project, where the page shows several', async () => {
    await start({ group: 'project' });
    expect(lines()[0]).toBe('app3');
    await press('View');
    document.querySelector<HTMLElement>('[role="combobox"][aria-label="Group"]')!.click();
    await settle();
    expect(wordsOf(document.querySelector('[role="listbox"]')!)).toBe('Folder Status None');
    useProjectsStore().tell([{ id: '', name: 'General' }, { id: 'web', name: 'Website' }] as Project[]);
    await settle();
    expect(lines()).toEqual(['General3', '- Big', '- Two', '- One', 'Website2', '- Page', '- Read me']);
  });

  it('has them in one list in the order that the person chooses', async () => {
    await start({ group: 'none' });
    expect(lines()).toEqual(['- Big', '- Two', '- One', '- Page', '- Read me']);
    await press('View');
    await choose('Order', 'Updated');
    expect(lines()).toEqual(['- One', '- Page', '- Two', '- Big', '- Read me']);
    await choose('Order', 'Name');
    expect(lines()).toEqual(['- Big', '- One', '- Page', '- Read me', '- Two']);
    await choose('Group', 'Folder');
    expect(lines()).toEqual(['app3', '- Big', '- One', '- Two', 'web2', '- Page', '- Read me']);
  });

  it('has at the end of each line what tells the specs apart', async () => {
    await start();
    expect([marks('Big'), marks('One'), marks('Two')]).toEqual([['1/2', 'Validated'], ['Task: Build it, running', 'Validated'], ['Complete']]);
    // The date says why the lines are in this order.
    await press('View');
    await choose('Order', 'Updated');
    expect([marks('Big'), marks('One')]).toEqual([['1/2', 'Dec 1', 'Validated'], ['Dec 20', 'Task: Build it, running', 'Validated']]);
    await choose('Order', 'Default');
    // Of one status, all have the same.
    await choose('Status', 'Validated');
    expect([marks('Big'), marks('One')]).toEqual([['1/2'], ['Task: Build it, running']]);
    // What a finished task has done is in the status.
    useTaskStore().tasks = [{ ...task, status: 'done' }];
    await settle();
    expect(marks('One')).toEqual([]);
  });

  it('drops what cannot be chosen any more', async () => {
    await start({ layout: 'board', group: 'author', status: 'complete', shown: ['task'] } as never);
    expect(lines()).toEqual(['app1', '- Big', '- Two']);
  });

  it('opens the group of the spec that is open', async () => {
    localStorage.clear();
    await start({ group: 'status' });
    lineOf('Validated').click();
    await settle();
    useSpecStore().focusSpec('specs/app/big/one.md');
    await settle();
    expect(lineOf('One').getAttribute('aria-current')).toBe('page');
  });

  it('can fold a folder while it shows only some, until it shows others', async () => {
    await start({ status: 'validated' });
    expect(lines()).toEqual(['app2', '- Big', '- One']);
    lineOf('app').click();
    await settle();
    expect(lines()).toEqual(['app2']);
    await fill(field('Find a spec'), 'one');
    expect(lines()).toEqual(['app1', '- Big', '- One']);
  });

  it('has the specs of all folders of the workspace in one list, and the roadmap of each', async () => {
    await start({ group: 'status' }, { [WS]: [aSpec('specs/a.md', { title: 'Alpha' })], [LIB]: [aSpec('specs/a.md', { title: 'Omega' })] }, '/plan', [WS, LIB]);
    expect(lines()).toEqual(['Drafted2', '- Alpha', '- Omega']);
    expect([...document.querySelectorAll('.list__roadmap')].map(wordsOf)).toEqual(['Roadmap shop', 'Roadmap lib']);
    lineOf('Omega').click();
    await settle();
    expect(text()).toContain(`The text of ${LIB}/specs/a.md`);
  });
});

describe('the specs in columns', () => {
  const PLAN = [
    aSpec('specs/app/a.md', { title: 'Alpha', status: 'drafted', updated: '2026-12-01' }), aSpec('specs/app/b.md', { title: 'Beta', status: 'drafted', updated: '2026-12-09' }, { blocked_by: ['specs/app/a.md'] }),
    aSpec('specs/web/c.md', { title: 'Gamma', status: 'complete' }), aSpec('specs/web/d.md', { title: 'Delta', status: 'archived' }),
  ];
  const columns = () => Object.fromEntries([...document.querySelectorAll('section[data-board-column]')].map((c) => [c.getAttribute('aria-label')!, [...c.querySelectorAll('.spec-card h3')].map((t) => t.textContent)]));
  const card = (name: string) => [...document.querySelectorAll('.spec-card')].find((c) => c.querySelector('h3')!.textContent === name)!;

  it('has one for each status that a spec has, and a press opens a spec in the list', async () => {
    const { router } = await open({ [WS]: PLAN });
    await press('View');
    await press('Columns');
    expect(router.currentRoute.value.fullPath).toBe('/plan?view=columns');
    expect(columns()).toEqual({ Drafted: ['Alpha', 'Beta'], Complete: ['Gamma'] });
    await press('Beta');
    expect([heading(), router.currentRoute.value.fullPath]).toEqual(['Beta', '/plan?spec=specs/app/b.md']);
    router.back();
    await settle();
    expect(columns().Drafted).toEqual(['Alpha', 'Beta']);
    // It is what the plan opens with from now on.
    await router.push('/plan');
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/plan?view=columns');
  });

  it('has a finished spec whose code has changed among the outdated ones', async () => {
    await open({ [WS]: PLAN }, '/plan?view=columns', { 'GET /specs/stale-candidates': { candidates: [{ path: 'specs/web/c.md', files: ['src/cart.ts'] }] } });
    expect(columns()).toEqual({ Drafted: ['Alpha', 'Beta'], Outdated: ['Gamma'] });
  });

  it('has on a card what tells it apart, and not its status', async () => {
    await open({ [WS]: [...PLAN, aSpec('specs/notes.md', { title: 'Notes', status: '' as never, doc: true })] }, '/plan?view=columns');
    expect(columns().Documents).toEqual(['Notes']);
    expect([wordsOf(card('Alpha')), wordsOf(card('Beta'))]).toEqual(['Alphaapp', 'BetaBlocked by 1 specapp']);
    expect(document.querySelector('.spec-card .glyph')).toBeNull();
    await press('View');
    await choose('Order', 'Updated');
    expect(columns().Drafted).toEqual(['Beta', 'Alpha']);
    expect(wordsOf(card('Alpha'))).toContain('Dec 1');
  });

  it('is searched from the bar, as the map is, and the words stay for the list', async () => {
    await open({ [WS]: PLAN }, '/plan?view=columns', undefined, [], UnderBar);
    await fill(field('Find a spec'), 'gam');
    expect(columns()).toMatchObject({ Drafted: [], Complete: ['Gamma'] });
    await fill(field('Find a spec'), 'zebra');
    expect(wordsOf(document.querySelector('main')!)).toContain('No matches for “zebra”.');
    await press('Clear');
    expect(columns().Drafted).toHaveLength(2);
    await fill(field('Find a spec'), 'gam');
    await press('View');
    await press('List');
    expect([(field('Find a spec') as HTMLInputElement).value, names()]).toEqual(['gam', ['Gamma']]);
  });

  it('folds a column, and goes from card to card with the arrows', async () => {
    await open({ [WS]: PLAN }, '/plan?view=columns');
    const link = (name: string) => card(name).querySelector<HTMLElement>('a')!;
    link('Alpha').focus();
    await key(link('Alpha'), 'ArrowDown');
    expect(document.activeElement).toBe(link('Beta'));
    await key(link('Beta'), 'ArrowRight');
    expect(document.activeElement).toBe(link('Gamma'));
    await press(/^Drafted/, document.querySelector('section[aria-label="Drafted"]')!);
    expect(columns().Drafted).toEqual([]);
  });

  it('says what could not be loaded, and has no columns without specs', async () => {
    await open({ [WS]: [] }, '/plan?view=columns', { 'GET /specs/tree': new Refusal(500, 'The disk is full.') });
    expect(alerts()).toEqual([expect.stringContaining('The specs could not be loaded. The disk is full.')]);
    server.answers({ 'GET /specs/tree': aTree({ [WS]: [] }) });
    useTaskStore().tasks = [aTask({ id: 't1' })];
    await useSpecStore().fetchTree();
    await settle();
    expect([wordsOf(document.querySelector('main')!), columns()]).toEqual(['No specs yet', {}]);
  });
});

describe('the views', () => {
  const PLAN = { [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] };
  const tiles = () => [...document.querySelectorAll('[role="radio"]')].map(wordsOf);
  const drawn = (name: string) => [...control(name).querySelectorAll('rect[fill]')].map((r) => r.getAttribute('fill')).sort();

  it('are drawn with the specs, and the map with the tasks too', async () => {
    const node = (kind: 'spec' | 'task', ref: string, status: string): GraphNode => ({ id: `${kind}:${ref}`, kind, ref, label: ref, status });
    await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha', status: 'validated' }), aSpec('specs/b.md', { title: 'Beta', status: 'complete' }), aSpec('specs/c.md', { status: 'archived' })] }, '/plan', {
      'GET /graph': { nodes: [node('spec', 'specs/a.md', 'validated'), node('spec', 'specs/b.md', 'complete'), node('task', 't1', 'waiting'), node('task', 't2', 'done')], edges: [{ from: 'spec:specs/a.md', to: 'task:t1', kind: 'dispatch' }], blocked: [] },
    });
    // The graph is loaded for the drawing, once somebody looks at it.
    const asked = server.sent('GET /graph').length;
    await press('View');
    expect(server.sent('GET /graph')).toHaveLength(asked + 1);
    const { part, done, wait } = GLYPH_COLOR;
    expect([tiles(), drawn('List'), drawn('Columns')]).toEqual([['List', 'Columns', 'Map'], [done, part].sort(), [done, part].sort()]);
    // What is over is not in the drawing of the map, because the map hides it at first.
    expect([drawn('Map'), control('Map').querySelectorAll('line').length]).toEqual([[part, wait].sort(), 1]);
    await press('View');
    await choose('Status', 'Validated');
    await press('View');
    expect([drawn('List'), drawn('Columns')]).toEqual([[part], [done, part].sort()]);
  });

  it('have on a phone no columns, whatever was chosen in a wide window', async () => {
    windowIs(390);
    localStorage.setItem('wallfacer-display:plan', '{"layout":"columns"}');
    await open(PLAN, '/plan', undefined, [], UnderBar);
    expect(row('Alpha')).toBeTruthy();
    await press('More actions', document.querySelector('header')!);
    await press('View', document.querySelector('[role="menu"]')!);
    expect(tiles()).toEqual(['List', 'Map']);
  });

  const isMap = () => !!document.querySelector('main[aria-label="Map of the plan"]');

  it('are chosen in View, and the one that was chosen stays', async () => {
    const { router } = await open(PLAN);
    await press('View');
    await press('Map');
    expect([isMap(), router.currentRoute.value.fullPath]).toEqual([true, '/plan?view=map']);
    await router.push('/plan');
    await settle();
    expect(isMap()).toBe(true);
    await press('List');
    expect([isMap(), router.currentRoute.value.fullPath]).toEqual([false, '/plan?view=list']);
  });

  it('are left with Back, for the one before', async () => {
    const { router } = await open(PLAN);
    await press('View');
    await press('Map');
    expect(isMap()).toBe(true);
    router.back();
    await settle();
    expect(isMap()).toBe(false);
    expect(names()).toEqual(['Alpha']);
  });

  it('keep the spec that is open in the list', async () => {
    const { router } = await open(PLAN);
    row('Alpha').click();
    await settle();
    await press('View');
    await press('Map');
    await press('List');
    expect(heading()).toBe('Alpha');
    await router.push('/plan');
    await settle();
    // The entry of the navigation closes it.
    expect([heading(), router.currentRoute.value.query]).toEqual(['Next steps', { view: 'list' }]);
  });

  it('a link to a spec opens it in the list, whichever was chosen', async () => {
    localStorage.setItem('wallfacer-display:plan', '{"layout":"map"}');
    await open(PLAN, '/plan?spec=specs/a.md');
    expect(isMap()).toBe(false);
    expect(heading()).toBe('Alpha');
  });

  it.each(['/mission', '/map'])('%s, the old address of the map, leads to it', (old) => {
    expect(routes.find((r) => r.path === old)?.redirect).toEqual({ path: '/plan', query: { view: 'map' } });
  });
});

describe('the next steps', () => {
  const SPECS = [
    aSpec('specs/a.md', { title: 'Alpha', status: 'drafted' }),
    aSpec('specs/b.md', { title: 'Beta', status: 'validated' }, { dispatchable: true }),
    aSpec('specs/c.md', { title: 'Gamma', status: 'validated' }, { dispatchable: true, blocked_by: ['specs/d.md'] }),
    aSpec('specs/d.md', { title: 'Delta', status: 'vague' }), aSpec('specs/e.md', { title: 'Epsilon', status: 'complete' }),
    aSpec('specs/f.md', { title: 'Zeta', status: 'validated', dispatched_task_id: 'run' }), aSpec('specs/g.md', { title: 'Eta', status: 'stale' }),
    aSpec('specs/h.md', { title: 'Theta', status: 'testing', dispatched_task_id: 'done' }),
  ];
  const TASKS = [
    aTask({ id: 'w', title: 'Sum the hours', status: 'waiting' }), aTask({ id: 'x', title: 'Print', status: 'failed' }), aTask({ id: 'b', title: 'Export as a file' }),
    aTask({ id: 'run', title: 'Zeta', status: 'in_progress' }), aTask({ id: 'done', title: 'Theta', status: 'done' }),
  ];
  const steps = () => [...document.querySelectorAll('main[aria-label="Next steps"] li')].map(textsIn);
  const start = async <Call extends string>(more?: Answers<Call>, on: Component = Page, specs = SPECS) => {
    const shown = await open({ [WS]: specs }, '/plan', more, [], on);
    useTaskStore().replace(TASKS);
    await settle();
    return shown;
  };

  it('are what the page shows while no spec is open: the specs that a person can go on with, the nearest to its end first', async () => {
    await start();
    expect(heading()).toBe('Next steps');
    expect(steps()).toEqual(['Testing Theta Open task', 'Validated Beta Dispatch', 'Drafted Alpha Validate', 'Outdated Eta Reopen']);
  });

  it('have the tasks that wait in one row, which leads to the board', async () => {
    const { router } = await start();
    expect(wordsOf(page())).not.toContain('Sum the hours');
    await press('2 waiting tasks');
    expect(router.currentRoute.value.fullPath).toBe('/board');
  });

  it('are behind one row of the list on a narrow screen', async () => {
    windowIs(390);
    const { host, router } = await start({}, UnderBar);
    const side = () => (host.querySelector('.plan')!.classList.contains('has-page') ? 'page' : 'list');
    expect(side()).toBe('list');
    await press('Next steps');
    expect([side(), heading()]).toEqual(['page', 'Next steps']);
    await press('All specs');
    expect(side()).toBe('list');

    await router.push('/plan?spec=specs/a.md');
    await settle();
    await press('Next steps');
    expect([side(), heading()]).toEqual(['page', 'Next steps']);
  });

  it('are taken from the row', async () => {
    const { router } = await start({ [TRANSITION]: {} });
    await press('Validate “Alpha”');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'validate', workspace: WS, path: 'specs/a.md' }]);
    await press(/^Open task “/);
    expect(router.currentRoute.value.fullPath).toBe('/board?task=done');
  });

  it('open the spec that the row names', async () => {
    const { router } = await start();
    await press('Alpha', page());
    expect(router.currentRoute.value.query.spec).toBe('specs/a.md');
  });

  it('are six of many, and the others on a press', async () => {
    await start({}, Page, Array.from({ length: 9 }, (_, i) => aSpec(`specs/${i}.md`, { title: `Spec ${i}`, status: 'drafted' })));
    expect(steps()).toHaveLength(6);
    await press('More');
    expect(steps()).toHaveLength(9);
  });

  it('say so when there are none', async () => {
    await open({ [WS]: [SPECS[4]] });
    useTaskStore().replace([TASKS[2]]);
    await settle();
    expect(text()).toContain('Nothing to do.');
    expect(control('Open chat').getAttribute('href')).toBe('/projects/first');
  });
});

describe('the list on a phone', () => {
  const SPECS = { [WS]: [aSpec('specs/a.md', { title: 'Alpha', status: 'drafted' }), aSpec('specs/b.md', { title: 'Beta', status: 'validated' })] };
  beforeEach(() => { windowIs(390); });

  it('is searched and filtered from the bar, which has neither while a spec is open', async () => {
    const { host, router } = await open(SPECS, '/plan', undefined, [], UnderBar);
    const bar = host.querySelector<HTMLElement>('.topbar')!;
    expect(host.querySelector('aside input')).toBeNull();
    if (!bar.querySelector('input')) await press('Find a spec', bar);
    await fill(field('Find a spec'), 'bet');
    expect(names()).toEqual(['Beta']);
    await fill(field('Find a spec'), '');
    await choose('Status', 'Drafted');
    expect(names()).toEqual(['Alpha']);
    await router.push('/plan?spec=specs/a.md');
    await settle();
    expect([bar.querySelector('input'), bar.querySelector('[role="combobox"]')]).toEqual([null, null]);
  });

  it('has the field for a new spec at its foot, which begins one in a chat', async () => {
    const { router } = await open(SPECS, '/plan', undefined, [], withFoot(Page));
    expect(() => control('New spec')).toThrow();
    await fill(fieldAtFoot()!, 'Export the week');
    await press('Send', atFoot()[0]);
    expect(useChatWindowStore().outbox).toEqual([{ text: '/create Export the week', fresh: true }]);
    expect(useChatWindowStore().open).toBe(true);
    await router.push('/plan?spec=specs/a.md');
    await settle();
    expect(fieldAtFoot()).toBeNull();
  });
});

describe('finished specs whose code has changed', () => {
  const folder = { [WS]: ['a', 'b', 'c'].map((n) => aSpec(`specs/${n}.md`, { title: `Spec ${n}`, status: n === 'c' ? 'drafted' : 'complete' })) };
  const both = { candidates: ['a', 'b'].map((n) => ({ path: `specs/${n}.md`, files: ['src/cart.ts'] })) };
  const only = () => control(/^2 outdated specs/);
  beforeEach(() => { localStorage.setItem('wallfacer-display:plan', '{"status":"drafted"}'); });

  it('are one row, which shows only them and then all again', async () => {
    await open(folder, '/plan', { 'GET /specs/stale-candidates': both });
    expect(names()).toEqual(['Spec c']);
    expect(wordsOf(only())).toBe('2 outdated specs');
    expect(() => control('Dismiss')).toThrow();
    only().click();
    await settle();
    expect(names()).toEqual(['Spec a', 'Spec b']);
    only().click();
    await settle();
    expect(names()).toEqual(['Spec c']);
  });

  it('have one mark, in the place of their status', async () => {
    localStorage.clear();
    await open(folder, '/plan?spec=specs/a.md', { 'GET /specs/stale-candidates': both });
    expect([...row('Spec a').querySelectorAll('.marks [role="img"]')].map((el) => el.getAttribute('aria-label'))).toEqual(['Outdated']);
  });

  it('are in one group with those that somebody has found outdated, and are counted with them', async () => {
    localStorage.setItem('wallfacer-display:plan', '{"group":"status"}');
    await open({ [WS]: [...folder[WS], aSpec('specs/d.md', { title: 'Spec d', status: 'stale' })] }, '/plan', { 'GET /specs/stale-candidates': both });
    expect(textsIn(document.querySelector('[role="tree"]')!)).toMatch(/^Drafted 1 Spec c Outdated 3 Spec a Spec b Spec d$/);
    expect(control(/^3 outdated specs/)).toBeTruthy();
    await choose('Status', 'Outdated');
    expect(names()).toEqual(['Spec a', 'Spec b', 'Spec d']);
    await choose('Status', 'Complete');
    expect(names()).toEqual([]);
  });

  it('are kept as they are, all at once, after a question', async () => {
    let found: Said<'GET /specs/stale-candidates'> = both;
    await open(folder, '/plan', { 'GET /specs/stale-candidates': () => found, 'POST /specs/dismiss-stale-candidates': () => { found = { candidates: [] }; return { dismissed: 2 }; } });
    only().click();
    await settle();
    await press('Dismiss');
    expect(server.sent('POST /specs/dismiss-stale-candidates')).toEqual([]);
    await press('Dismiss', dialog());
    expect(server.sent('POST /specs/dismiss-stale-candidates')).toHaveLength(1);
    expect(only).toThrow();
    // The list goes back to what it showed before.
    expect(names()).toEqual(['Spec c']);
  });

  it('say nothing while there are none, and why when they cannot be found', async () => {
    let answer: Said<'GET /specs/stale-candidates'> = { candidates: [] };
    await open(folder, '/plan', { 'GET /specs/stale-candidates': () => answer });
    expect(document.querySelector('.outdated')).toBeNull();
    answer = new Refusal(500, 'The history cannot be read.');
    document.dispatchEvent(new Event('visibilitychange'));
    await settle();
    expect(alerts()).toEqual(['The specs could not be compared with the code. The history cannot be read.']);
  });
});

describe('a plan without specs', () => {
  it('says what a spec is, and begins one in the chat', async () => {
    await open({ [WS]: [] });
    expect(wordsOf(page())).toBe('A spec describes a feature for agents to build.New');
    await press('New spec');
    expect(useChatWindowStore().open).toBe(true);
    expect(useChatWindowStore().begun).toEqual({ text: '/create ' });
  });

  it('has no list, no search and no menu while there are no tasks either, also where the map was chosen', async () => {
    localStorage.setItem('wallfacer-display:plan', '{"layout":"map"}');
    await open({ [WS]: [] });
    expect([...document.querySelectorAll('button, input, a')].map(wordsOf)).toEqual(['New']);
    expect(document.querySelector('aside')).toBeNull();
    // Its first spec brings all of them.
    server.answers({ 'GET /specs/tree': aTree({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] }) });
    await useSpecStore().fetchTree();
    await settle();
    await press('View');
    await press('List');
    expect(row('Alpha')).toBeTruthy();
  });

  it('has the tasks, in the map and as prompts, where there are some', async () => {
    await open({ [WS]: [] });
    useTaskStore().tasks = [aTask({ id: 't1' })];
    await settle();
    control(/^Tasks/);
    expect(() => field('Find a spec')).toThrow();
    await press('View');
    await press('Map');
    await press('New spec');
    expect(useChatWindowStore().open).toBe(true);
  });

  it('is not what a failed request shows', async () => {
    await open({ [WS]: [] }, '/plan', { 'GET /specs/tree': new Refusal(500, 'The folder cannot be read.') });
    expect(document.body.textContent).not.toContain('A spec describes a feature');
    expect(alerts()[0]).toContain('The specs could not be loaded. The folder cannot be read.');
    server.answers({ 'GET /specs/tree': aTree({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] }) });
    await press('Retry');
    expect(row('Alpha')).toBeTruthy();
  });
});
