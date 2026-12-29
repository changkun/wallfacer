import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { GraphNode, SpecNode } from '../api/types';
import { useChatStore } from '../chat/chats';
import { useChatWindowStore } from '../chat/chatWindow';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { notText, theText } from '../../tests/files';
import { alerts, connection, control, FakeStream, fill, gone, key, openWorkspace, press, Refusal, serve, settle, show, stores, together, wordsOf, type Answers, type Said } from '../../tests/page';
import { aSpec, aTree } from '../../tests/specs';
import { aPage, aPull, work } from '../../tests/shipping';
import { aTask } from '../../tests/task';
import { routes } from '../router';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import PlanPage from './PlanPage.vue';

const mermaid = vi.hoisted(() => ({ enhanceMermaid: vi.fn(), watchThemeReinit: vi.fn() }));
vi.mock('../ui/diagram/diagrams', () => mermaid);

const Page = { components: { PlanPage, ConfirmDialog, Toaster }, template: '<PlanPage /><ConfirmDialog /><Toaster />' };
const WS = '/home/ada/shop';
const LIB = '/home/ada/lib';
const HEADER = '---\ntitle: x\nstatus: drafted\n---\n\n';
const TRANSITION = 'POST /specs/transition';

let pinia: ReturnType<typeof stores>;
let server: ReturnType<typeof serve>;
let files: Record<string, string | Refusal>;
beforeEach(() => {
  localStorage.setItem('wallfacer-spec-expanded', JSON.stringify(['__track__other', `${WS}__track__other`, `${LIB}__track__other`]));
  pinia = stores();
  mermaid.enhanceMermaid.mockClear();
  files = {};
});

/** Opens the plan on these specs, with a server that knows them. */
async function open<Call extends string>(folders: Record<string, SpecNode[]>, at = '/plan', more?: Answers<Call>, roadmaps: string[] = []) {
  server = serve({
    'GET /specs/tree': aTree(folders, roadmaps),
    'GET /comments': { threads: [] },
    'GET /graph': { nodes: [], edges: [], critical_path: [], blocked: [] },
    'GET /specs/stale-candidates': { candidates: [] },
    'GET /explorer/task-prompts': [],
    'GET /explorer/file': (_b: never, url: URL) => {
      const path = url.searchParams.get('path')!;
      const file = files[path] ?? `${HEADER}# x\n\nThe text of ${path}.\n`;
      return typeof file === 'string' ? theText(file) : file;
    },
    'GET /api/me': null,
    'GET /shipping': aPage({ repositories: [] }),
  }, more);
  openWorkspace('one', Object.keys(folders));
  useTaskStore().tasks = [];
  return show(Page, { pinia, at });
}
const page = () => document.querySelector('[data-plan-pane]')!;
const heading = () => document.querySelector('[data-plan-pane] h1')?.textContent;
const text = () => page().textContent!.replace(/\s+/g, ' ');
// Of the specs; a group of them has a row too.
const rows = () => [...document.querySelectorAll<HTMLElement>('[role="treeitem"][aria-level="2"]')];
const names = () => rows().map((r) => r.querySelector('.tree__name')!.textContent);
const row = (name: string) => {
  const found = rows().find((r) => r.textContent!.includes(name));
  if (!found) throw new Error(`no row ${name} in ${rows().map((r) => r.textContent!.trim()).join(' | ')}`);
  return found;
};
const dialog = () => document.querySelector('[role="dialog"], [role="alertdialog"]')!;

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
    expect(text()).toContain('Roadmap of lib');
  });

  it('two folders of one name are told apart, in the list and on the page', async () => {
    const other = '/home/bo/shop';
    await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })], [other]: [aSpec('specs/a.md', { title: 'Alpha' })] }, `/plan?spec=specs/a.md&folder=${other}`);
    expect([...document.querySelectorAll('aside h2')].map((h) => h.textContent!.trim())).toEqual(['ada/shop', 'bo/shop']);
    expect(document.querySelector('.facts')!.textContent).toContain('bo/shop');
  });

  it('the page names the folder also when the others of the workspace have no specs', async () => {
    const at = '/plan?spec=specs/a.md';
    const specs = { [WS]: [aSpec('specs/a.md')], [LIB]: [] };
    await open(specs, at, { 'GET /specs/tree': aTree({ [WS]: specs[WS] }) });
    expect(document.querySelector('.facts__line')!.textContent).toContain('shop');
    document.body.innerHTML = '';
    await open({ [WS]: specs[WS] }, at);
    expect(document.querySelector('.facts__line')!.textContent).not.toContain('shop');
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
    await press(/^Task prompts/);
    await press('Tidy up');
    expect(heading()).toBe('Tidy up');
    expect(page().querySelector('strong')?.textContent).toBe('unused');
    expect(server.calls.filter((c) => !c.call.startsWith('GET'))).toEqual([]);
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
    expect([...document.querySelectorAll('[role^="menuitem"]')].map((i) => i.textContent!.trim())).toEqual(['One', 'Two']);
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

  it('a draft is validated, in its folder', async () => {
    await open(one({ status: 'drafted' }), at, { [TRANSITION]: {} });
    server.answers({ 'GET /specs/tree': aTree(one({ status: 'validated' }, { dispatchable: true })) });
    await press('Validate');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'validate', workspace: WS, path: 'specs/a.md' }]);
    expect(control('Dispatch')).toBeTruthy();
  });

  it('says what a vague one lacks, and leaves the chat to the button of the bar', async () => {
    await open(one({ status: 'vague' }), at);
    expect(document.querySelector('.notice')!.textContent).toBe('Describe what to build and how to test it.');
    expect(() => control(/chat/i)).toThrow();
  });

  it('says nothing is missing from a vague one while an agent writes', async () => {
    await open(one({ status: 'vague' }), at, { 'GET /agent/sessions': { threads: [], active_id: '', busy_thread_id: 'c1' } });
    await vi.waitFor(() => expect(useChatStore().busy).toBe('c1'));
    await settle();
    expect(document.querySelector('.notice')).toBeNull();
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

  it('names the specs that should come first, before it dispatches', async () => {
    await open({
      [WS]: [aSpec('specs/a.md', { title: 'Alpha', status: 'validated', depends_on: ['specs/b.md'] }, { dispatchable: true, blocked_by: ['specs/b.md'] }), aSpec('specs/b.md', { title: 'Beta' })],
    }, at, { [TRANSITION]: { dispatched: [{ spec_path: 'specs/a.md', task_id: 't9' }], errors: [] } });
    expect(text()).toContain('Depends on “Beta”');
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
    expect(control('Build it').getAttribute('href')).toBe('/board?task=t1');
    await press('Undispatch');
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
    expect(control(/^#7/).getAttribute('href')).toBe('https://github.com/a/b/pull/7');
    expect(server.calls.some((c) => c.call.endsWith('/pr'))).toBe(false);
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
    expect(text()).toContain('Deleted');
    expect(document.body.textContent).not.toContain('gone');
    await press('Remove link');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'undispatch', workspace: WS, paths: ['specs/a.md'] }]);
  });

  it('breaking a spec down asks first and then tells the chat', async () => {
    await open(one({ status: 'drafted' }), at);
    const say = vi.spyOn(useChatWindowStore(), 'say').mockImplementation(() => undefined as never);
    await press('Break down');
    expect(say).not.toHaveBeenCalled();
    await press('Break down', dialog());
    expect(say).toHaveBeenCalledWith('/break-down');
  });

  it('an archived spec can only be read and unarchived', async () => {
    await open(one({ status: 'archived' }), at, { [TRANSITION]: {} });
    expect(() => control('Archive', page())).toThrow();
    expect(() => control('Break down')).toThrow();
    await press('Unarchive');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'unarchive', workspace: WS, path: 'specs/a.md' }]);
  });

  it('archiving a spec with others under it names them', async () => {
    await open({ [WS]: [
      aSpec('specs/a.md', { title: 'Alpha', status: 'complete' }, { is_leaf: false, children: ['specs/a/b.md'] }),
      aSpec('specs/a/b.md', { title: 'Beta', status: 'complete' }, { depth: 1 }),
    ] }, at, { [TRANSITION]: {} });
    await press('Archive');
    expect(dialog().textContent).toContain('This also archives “Beta”');
    expect(server.sent(TRANSITION)).toEqual([]);
  });

  it('a spec that may be stale shows the files and both answers', async () => {
    await open(one({ status: 'complete' }), at, {
      'GET /specs/stale-candidates': { candidates: [{ path: 'specs/a.md', files: ['src/cart.ts'], reason: '1 file has changed' }] }, [TRANSITION]: {},
    });
    expect(control('src/cart.ts').getAttribute('href')).toBe(`/files?file=${WS}/src/cart.ts`);
    await press('Mark as stale');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'stale', workspace: WS, path: 'specs/a.md' }]);
  });

  it('everything that was missing is loaded when the server is back', async () => {
    let up = false;
    const whenUp = <T>(answer: T) => () => (up ? answer : gone());
    await open(one({ status: 'complete' }), at, {
      'GET /specs/tree': whenUp(aTree(one({ status: 'complete' }))),
      'GET /specs/stale-candidates': whenUp({ candidates: [{ path: 'specs/a.md', files: ['src/cart.ts'], reason: '1 file has changed' }] }),
    });
    await connection('away');
    expect(document.body.textContent).toContain('The specs could not be loaded.');
    expect(alerts()).toEqual([]);
    up = true;
    await connection('back');
    expect(rows()).toHaveLength(1);
    expect(text()).toContain('src/cart.ts');
  });

  it('a document can get a spec header', async () => {
    await open(one({ doc: true }), at, { [TRANSITION]: {} });
    expect(text()).not.toContain('Drafted');
    await press('Add spec header');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'migrate', workspace: WS, path: 'specs/a.md' }]);
  });

  it('a dependency shows its title, and one that is missing says so', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { depends_on: ['specs/b.md', 'specs/none.md'] }), aSpec('specs/b.md', { title: 'Beta', status: 'complete' })] }, at);
    expect(control('Beta', page()).getAttribute('href')).toBe('/plan?spec=specs/b.md');
    expect(text()).toContain('specs/none.mdNot found');
  });

  it('a dependency in another folder of the workspace leads there', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { depends_on: ['specs/b.md'] })], [LIB]: [aSpec('specs/b.md', { title: 'Beta' })] }, `/plan?spec=specs/a.md&folder=${WS}`);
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

  it('shows archived specs when their status is chosen', async () => {
    await open(several);
    expect(() => row('Delta')).toThrow();
    await press('Filter specs');
    await press('Archived');
    expect(row('Delta')).toBeTruthy();
    expect(() => row('Alpha')).toThrow();
  });

  it('is walked with the arrow keys, and Space selects', async () => {
    await open(several);
    row('Alpha').focus();
    await key(row('Alpha'), 'ArrowDown');
    expect(document.activeElement).toBe(row('Beta'));
    await key(row('Beta'), 'End');
    expect(document.activeElement).toBe(row('Gamma'));
    await key(row('Gamma'), ' ');
    expect(control('Dispatch 1 spec')).toBeTruthy();
    await key(row('Alpha'), ' ', { shiftKey: true });
    expect(control('Dispatch 2 specs')).toBeTruthy();
  });

  it('selects everything up to the row that is clicked with Shift', async () => {
    await open({ [WS]: ['a', 'b', 'c', 'd', 'e'].map((n) => aSpec(`specs/${n}.md`, { title: n }, { dispatchable: true })) });
    const box = (i: number) => rows()[i].querySelector('input')!;
    box(0).dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }));
    await settle();
    box(4).dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, shiftKey: true }));
    await settle();
    expect(control('Dispatch 5 specs')).toBeTruthy();
  });

  it('stays when all specs are archived, so that they can be brought back', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha', status: 'archived' })] });
    await press('Filter specs');
    await press('Archived');
    expect(row('Alpha')).toBeTruthy();
  });

  it('dispatches the selection with one request for each folder', async () => {
    await open({
      [WS]: [aSpec('specs/a.md', { title: 'Alpha' }, { dispatchable: true })],
      [LIB]: [aSpec('specs/a.md', { title: 'Omega' }, { dispatchable: true })],
    }, '/plan', { [TRANSITION]: { dispatched: [{ spec_path: 'specs/a.md', task_id: 't1' }], errors: [] } });
    await key(row('Alpha'), ' ');
    await key(row('Omega'), ' ');
    await press('Dispatch 2 specs');
    await press('Dispatch', dialog());
    expect((server.sent(TRANSITION) as { workspace: string }[]).map((b) => b.workspace)).toEqual([WS, LIB]);
    expect(() => control('Dispatch 2 specs')).toThrow();
  });

  it('is resized with the pointer and the keys within its limits, and folds away when drawn narrow', async () => {
    await open(several);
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
    await drag(-150);
    expect(localStorage.getItem('wallfacer-spec-tree-collapsed')).toBe('1');
    await press('Show list');
    expect(localStorage.getItem('wallfacer-spec-tree-collapsed')).toBe('0');
    await press('Hide the list');
    expect(control('Show list')).toBeTruthy();
  });

  it('follows the tree that the server streams', async () => {
    await open(several);
    FakeStream.of('/specs/stream').send('snapshot', aTree({ [WS]: [aSpec('specs/z.md', { title: 'Zeta' })] }));
    await settle();
    expect(names()).toEqual(['Zeta']);
  });
});

describe('the two views', () => {
  const PLAN = { [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] };
  const view = () => document.querySelector('[role="radiogroup"], .seg')!;
  const isMap = () => !!document.querySelector('main[aria-label="Map of the plan"]');

  it('are one press apart, and the one that was chosen stays', async () => {
    const { router } = await open(PLAN);
    await press('Map', view());
    expect([isMap(), router.currentRoute.value.fullPath]).toEqual([true, '/plan?view=map']);
    await router.push('/plan');
    await settle();
    expect(isMap()).toBe(true);
    await press('List', view());
    expect([isMap(), router.currentRoute.value.fullPath]).toEqual([false, '/plan']);
  });

  it('a link to a spec opens it in the list, whichever was chosen', async () => {
    localStorage.setItem('wallfacer-plan-view', 'map');
    await open(PLAN, '/plan?spec=specs/a.md');
    expect(isMap()).toBe(false);
    expect(heading()).toBe('Alpha');
  });

  it.each(['/mission', '/map'])('%s, the old address of the map, leads to it', (old) => {
    expect(routes.find((r) => r.path === old)?.redirect).toEqual({ path: '/plan', query: { view: 'map' } });
  });
});

describe('what comes next', () => {
  const ref = (node: Partial<GraphNode> & Pick<GraphNode, 'ref' | 'kind' | 'status'>): GraphNode => ({ depth: 0, id: `${node.kind}:${node.ref}`, label: node.ref, workspace: WS, ...node });
  const group = (name: string) => [...document.querySelectorAll(`section[aria-label="${name}"] li`)].map(wordsOf);
  const TASKS = [
    aTask({ id: 'w', title: 'Sum the hours', status: 'waiting' }), aTask({ id: 'b', title: 'Export as a file' }),
    aTask({ id: 'later', title: 'Print the file' }), aTask({ id: 'd', title: 'Old work', status: 'done' }),
  ];
  const GRAPH = {
    nodes: [
      ref({ kind: 'spec', ref: 'specs/a.md', label: 'Alpha', status: 'drafted', available_actions: ['validate'] }),
      ref({ kind: 'spec', ref: 'specs/z.md', label: 'Zeta', status: 'complete' }),
      ...TASKS.map((t) => ref({ kind: 'task', ref: t.id, label: t.title, status: t.status })),
    ],
    edges: [], critical_path: [], blocked: ['task:later'],
  };
  const start = async <Call extends string>(more?: Answers<Call>) => {
    const shown = await open({ [WS]: [aSpec('specs/a.md', { title: 'Alpha', status: 'drafted' })] }, '/plan', together({ 'GET /graph': GRAPH }, more));
    useTaskStore().replace(TASKS);
    await settle();
    return shown;
  };

  it('is what the page shows while no spec is open, and leaves out what cannot go on', async () => {
    await start();
    expect(heading()).toBe('Next steps');
    expect(group('Waiting for you')).toEqual(['Sum the hoursWaiting']);
    expect(group('Ready to start')).toEqual(['Export as a fileBacklogStart']);
    expect(group('Specs in progress')).toEqual(['AlphaDraftedValidate']);
  });

  it('takes the place of the list on a narrow screen', async () => {
    const { host, router } = await start();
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

  it('takes the step from the row', async () => {
    await start({ 'PATCH /tasks/b': aTask({ id: 'b', status: 'in_progress' }), [TRANSITION]: {} });
    await press('Start');
    expect(server.sent('PATCH /tasks/b')).toEqual([{ status: 'in_progress' }]);
    await press('Validate');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'validate', workspace: WS, path: 'specs/a.md' }]);
  });

  it('a row opens what it names', async () => {
    const { router } = await start();
    await press('Alpha', page());
    expect(router.currentRoute.value.query.spec).toBe('specs/a.md');
    await router.push('/plan');
    await settle();
    await press('Sum the hours', page());
    expect(router.currentRoute.value.fullPath).toBe('/board?task=w');
  });

  it('shows six of many, and the others on a press', async () => {
    const many = Array.from({ length: 9 }, (_, i) => ref({ kind: 'spec', ref: `specs/${i}.md`, label: `Spec ${i}`, status: 'drafted', available_actions: ['validate'] }));
    await start({ 'GET /graph': { ...GRAPH, nodes: many } });
    expect(group('Specs in progress')).toHaveLength(6);
    await press('Show 3 more');
    expect(group('Specs in progress')).toHaveLength(9);
  });

  it('says so when nothing is left to do', async () => {
    await start({ 'GET /graph': { ...GRAPH, nodes: [] } });
    expect(text()).toContain('Nothing to do.');
    expect(control('Plan in the chat').getAttribute('href')).toBe('/chat');
  });
});

describe('finished specs whose code has changed', () => {
  const folder = { [WS]: ['a', 'b', 'c'].map((n) => aSpec(`specs/${n}.md`, { title: `Spec ${n}`, status: n === 'c' ? 'drafted' : 'complete' })) };
  const both = { candidates: ['a', 'b'].map((n) => ({ path: `specs/${n}.md`, files: ['src/cart.ts'] })) };
  const only = () => control(/^2 outdated specs/);
  beforeEach(() => { localStorage.setItem('wallfacer-spec-filter', 'drafted'); });

  it('are one row, which shows only them and then all again', async () => {
    await open(folder, '/plan', { 'GET /specs/stale-candidates': both });
    expect(names()).toEqual(['Spec c']);
    expect(() => control('Mark as up to date')).toThrow();
    only().click();
    await settle();
    expect(names()).toEqual(['Spec a', 'Spec b']);
    only().click();
    await settle();
    expect(names()).toEqual(['Spec c']);
  });

  it('are kept as they are, all at once, after a question', async () => {
    let found: Said<'GET /specs/stale-candidates'> = both;
    await open(folder, '/plan', { 'GET /specs/stale-candidates': () => found, 'POST /specs/dismiss-stale-candidates': () => { found = { candidates: [] }; return { dismissed: 2 }; } });
    only().click();
    await settle();
    await press('Mark as up to date');
    expect(server.sent('POST /specs/dismiss-stale-candidates')).toEqual([]);
    await press('Mark as up to date', dialog());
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
    expect(text()).toContain('A spec describes a feature');
    expect(document.body.textContent).toContain('No specs yet.');
    await press('New spec', page());
    expect(useChatWindowStore().open).toBe(true);
    expect(useChatWindowStore().begun).toEqual({ text: '/create ' });
  });

  it('is not what a failed request shows', async () => {
    await open({ [WS]: [] }, '/plan', { 'GET /specs/tree': new Refusal(500, 'The folder cannot be read.') });
    expect(document.body.textContent).not.toContain('A spec describes a feature');
    expect(alerts()[0]).toContain('The specs could not be loaded. The folder cannot be read.');
    server.answers({ 'GET /specs/tree': aTree({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] }) });
    await press('Try again');
    expect(row('Alpha')).toBeTruthy();
  });
});
