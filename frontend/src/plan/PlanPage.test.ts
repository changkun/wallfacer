import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { SpecNode } from '../api/types';
import { useChatWindowStore } from '../chat/chatWindow';
import { useConfigStore } from '../stores/config';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { FakeEventSource, Refusal, alerts, connection, control, fill, gone, key, press, serve, settle, show, stores } from '../../tests/page';
import { aSpec, aTree } from '../../tests/specs';
import { aTask } from '../../tests/task';
import ConfirmDialog from '../ui/ConfirmDialog.vue';
import Toaster from '../ui/Toaster.vue';
import PlanPage from './PlanPage.vue';

const mermaid = vi.hoisted(() => ({ enhanceMermaid: vi.fn(), watchThemeReinit: vi.fn() }));
vi.mock('../lib/mermaidRender', () => mermaid);
vi.mock('../chat/AgentChatPanel.vue', () => ({ default: { template: '<div>the chat</div>' } }));

const Page = { components: { PlanPage, ConfirmDialog, Toaster }, template: '<PlanPage /><ConfirmDialog /><Toaster />' };
const WS = '/home/ada/shop';
const LIB = '/home/ada/lib';
const HEADER = '---\ntitle: x\nstatus: drafted\n---\n\n';
const TRANSITION = 'POST /api/specs/transition';

let pinia: ReturnType<typeof stores>;
let server: ReturnType<typeof serve>;
let answers: Record<string, unknown>;
let files: Record<string, string | Refusal>;
beforeEach(() => {
  localStorage.setItem('wallfacer-spec-expanded', JSON.stringify(['__track__other', `${WS}__track__other`, `${LIB}__track__other`]));
  pinia = stores();
  mermaid.enhanceMermaid.mockClear();
  files = {};
});

/** Opens the plan on these specs, with a server that knows them. */
async function open(folders: Record<string, SpecNode[]>, at = '/plan', more: Record<string, unknown> = {}, roadmaps: string[] = []) {
  answers = {
    'GET /api/specs/tree': aTree(folders, roadmaps),
    'GET /api/specs/stale-candidates': { candidates: [] },
    'GET /api/explorer/task-prompts': [],
    'GET /api/explorer/file': (_b: never, url: URL) => files[url.searchParams.get('path')!] ?? `${HEADER}# x\n\nThe text of ${url.searchParams.get('path')}.\n`,
    'GET /api/auth/me': null,
    'GET /api/tasks/pulls': { pulls: {} },
    ...more,
  };
  server = serve(answers);
  useConfigStore().$patch({ server: { workspaces: Object.keys(folders), auth_enabled: false } as never });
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

  it('a link in the text to another spec opens it here', async () => {
    files[`${WS}/specs/local/a.md`] = `${HEADER}See [the other](../b.md) and [the web](https://example.com/).\n`;
    const { router } = await open({ [WS]: [aSpec('specs/local/a.md'), aSpec('specs/b.md', { title: 'Beta' })] }, '/plan?spec=specs/local/a.md');
    await press('the other');
    expect(router.currentRoute.value.query.spec).toBe('specs/b.md');
    expect(heading()).toBe('Beta');
  });

  it('looking at the prompt of a task asks the chat for nothing', async () => {
    const task = aTask({ id: 't1', title: 'Tidy up', prompt: 'Remove what is **unused**.' });
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan', {
      'GET /api/explorer/task-prompts': [{ task_id: 't1', title: 'Tidy up', status: 'backlog' }], 'GET /api/tasks/t1': task,
    });
    useTaskStore().tasks = [task];
    await settle();
    await press('Tidy up');
    expect(heading()).toBe('Tidy up');
    expect(page().querySelector('strong')?.textContent).toBe('unused');
    expect(server.calls.filter((c) => !c.call.startsWith('GET'))).toEqual([]);
    expect(control('Open task').getAttribute('href')).toBe('/board?task=t1');
  });

  it('says when the task of a prompt is gone', async () => {
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan?task=gone', { 'GET /api/tasks/gone': new Refusal(404, 'no', 'not_found') });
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
    FakeEventSource.of('/api/explorer/file/stream').send('changed', {});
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
    files[`${WS}/specs/gone.md`] = new Refusal(404, 'This file or folder does not exist any more. Reload the list of files.', 'file_not_found');
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan?spec=specs/gone.md');
    expect(alerts()[0]).toContain('The spec could not be opened. There is no file at this path.');
    expect(alerts()[0]).not.toContain('list of files');
  });

  it('shows a file whose header the server cannot read, and says so', async () => {
    files[`${WS}/specs/bad.md`] = '---\ntitle: a: [b\n---\n\ntext\n';
    await open({ [WS]: [aSpec('specs/a.md')] }, '/plan?spec=specs/bad.md');
    expect(alerts()[0]).toContain('The header of this spec cannot be read');
    expect(text()).toContain('title: a: [b');
  });
});

describe('what comes next', () => {
  const at = '/plan?spec=specs/a.md';
  const one = (header: Parameters<typeof aSpec>[1], node: Parameters<typeof aSpec>[2] = {}) => ({ [WS]: [aSpec('specs/a.md', { title: 'Alpha', ...header }, node)] });

  it('a draft is validated, in its folder', async () => {
    await open(one({ status: 'drafted' }), at, { [TRANSITION]: {} });
    answers['GET /api/specs/tree'] = aTree(one({ status: 'validated' }, { dispatchable: true }));
    await press('Validate');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'validate', workspace: WS, path: 'specs/a.md' }]);
    expect(control('Dispatch')).toBeTruthy();
  });

  it('says why a spec was not validated', async () => {
    await open(one({ status: 'drafted' }), at, { [TRANSITION]: new Refusal(409, 'The spec has no title.') });
    await press('Validate');
    expect(alerts().join()).toContain('The spec was not validated. The spec has no title.');
  });

  it('dispatches only what the server says can be dispatched', async () => {
    await open(one({ status: 'validated' }, { dispatchable: false, is_leaf: false }), at);
    expect(() => control('Dispatch')).toThrow();
  });

  it('names the specs that should come first, before it dispatches', async () => {
    await open({
      [WS]: [aSpec('specs/a.md', { title: 'Alpha', status: 'validated', depends_on: ['specs/b.md'] }, { dispatchable: true, blocked_by: ['specs/b.md'] }), aSpec('specs/b.md', { title: 'Beta' })],
    }, at, { [TRANSITION]: { dispatched: [{ spec_path: 'specs/a.md', task_id: 't9' }], errors: [] } });
    expect(text()).toContain('Next “Beta” should come first');
    await press('Dispatch');
    expect(dialog().textContent).toContain('“Beta” has to come first');
    await press('Dispatch anyway');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'dispatch', workspace: WS, paths: ['specs/a.md'], run: false }]);
  });

  it('tells which specs were refused by their titles', async () => {
    await open(one({ status: 'validated' }, { dispatchable: true }), at, {
      [TRANSITION]: new Refusal(400, 'No spec was dispatched.', 'specs_refused', { errors: [{ spec_path: 'specs/a.md', code: 'already_dispatched', message: 'It has a task already.' }] }),
    });
    await press('Dispatch');
    await press('Dispatch', dialog());
    expect(dialog().textContent).toContain('Alpha');
    expect(dialog().textContent).toContain('It has a task already.');
    expect(document.body.textContent).not.toContain('already_dispatched');
  });

  it('a dispatched spec leads to its task, and can be taken back', async () => {
    const task = aTask({ id: 't1', title: 'Build it', status: 'in_progress' });
    await open(one({ status: 'validated', dispatched_task_id: 't1' }), at, { 'GET /api/tasks/t1': task, [TRANSITION]: {} });
    useTaskStore().tasks = [task];
    await settle();
    expect(control('Build it').getAttribute('href')).toBe('/board?task=t1');
    await press('Undispatch');
    expect(dialog().textContent).toContain('Its task is cancelled');
    await press('Cancel the task');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'undispatch', workspace: WS, paths: ['specs/a.md'] }]);
  });

  it('a dispatched spec shows the open pull request of its task', async () => {
    const task = aTask({ id: 't1', title: 'Build it', status: 'waiting', branch_name: 'task/1' });
    await open(one({ status: 'validated', dispatched_task_id: 't1' }), at, {
      'GET /api/tasks/t1': task, 'GET /api/tasks/pulls': { pulls: { t1: { number: 7, title: 'Export', state: 'open', html_url: 'https://github.com/a/b/pull/7', draft: true } } },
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
    await open(one({ status: 'validated', dispatched_task_id: 'gone' }), at, { 'GET /api/tasks/gone': new Refusal(404, 'no', 'not_found'), [TRANSITION]: {} });
    expect(text()).toContain('The linked task no longer exists.');
    expect(document.body.textContent).not.toContain('gone');
    await press('Clear the link');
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
    expect(dialog().textContent).toContain('“Beta” is archived with it');
    expect(server.sent(TRANSITION)).toEqual([]);
  });

  it('a spec that may be stale shows the files and both answers', async () => {
    await open(one({ status: 'complete' }), at, {
      'GET /api/specs/stale-candidates': { candidates: [{ path: 'specs/a.md', title: 'Alpha', files: ['src/cart.ts'] }] }, [TRANSITION]: {},
    });
    expect(text()).toContain('src/cart.ts');
    await press('Mark as stale');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'stale', workspace: WS, path: 'specs/a.md' }]);
  });

  it('everything that was missing is loaded when the server is back', async () => {
    let up = false;
    const whenUp = (answer: unknown) => () => (up ? answer : gone());
    await open(one({ status: 'complete' }), at, {
      'GET /api/specs/tree': whenUp(aTree(one({ status: 'complete' }))),
      'GET /api/specs/stale-candidates': whenUp({ candidates: [{ path: 'specs/a.md', title: 'Alpha', files: ['src/cart.ts'] }] }),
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
    expect(text()).toContain('This file has no spec header');
    expect(text()).not.toContain('Next');
    await press('Add spec header');
    expect(server.sent(TRANSITION)).toEqual([{ action: 'migrate', workspace: WS, path: 'specs/a.md' }]);
  });

  it('a dependency shows its title, and one that is missing says so', async () => {
    await open({ [WS]: [aSpec('specs/a.md', { depends_on: ['specs/b.md', 'specs/none.md'] }), aSpec('specs/b.md', { title: 'Beta', status: 'complete' })] }, at);
    expect(control('Beta', page()).getAttribute('href')).toBe('/plan?spec=specs/b.md');
    expect(text()).toContain('specs/none.mdNot found');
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
    await press('Clear the search');
    expect(rows().length).toBe(3);
  });

  it('shows archived specs when asked', async () => {
    await open(several);
    expect(() => row('Delta')).toThrow();
    await press('Archived');
    expect(row('Delta').previousElementSibling!.textContent).toBe('Archived');
    expect(row('Delta').querySelector('.tree__dot')).toBeNull();
    expect(row('Alpha').querySelector('.tree__dot')).toBeTruthy();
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
    expect(document.querySelector('aside')!.textContent).toMatch(/[Aa]rchived/);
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
      document.dispatchEvent(new PointerEvent('pointermove', { clientX: 280 + by }));
      document.dispatchEvent(new PointerEvent('pointerup'));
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
    await press('Show the list');
    expect(localStorage.getItem('wallfacer-spec-tree-collapsed')).toBe('0');
    await press('Hide the list');
    expect(control('Show the list')).toBeTruthy();
  });

  it('follows the tree that the server streams', async () => {
    await open(several);
    FakeEventSource.of('/api/specs/stream').send('snapshot', aTree({ [WS]: [aSpec('specs/z.md', { title: 'Zeta' })] }));
    await settle();
    expect(names()).toEqual(['Zeta']);
  });
});

describe('a plan without specs', () => {
  it('says what specs are for and shows the chat', async () => {
    await open({ [WS]: [] });
    expect(document.querySelector('h1')?.textContent).toBe('Turn an idea into tasks');
    expect(document.body.textContent).toContain('the chat');
    expect(document.querySelector('aside')).toBeNull();
  });

  it('is not what a failed request shows', async () => {
    await open({ [WS]: [] }, '/plan', { 'GET /api/specs/tree': new Refusal(500, 'The folder cannot be read.') });
    expect(document.body.textContent).not.toContain('Turn an idea into tasks');
    expect(alerts()[0]).toContain('The specs could not be loaded. The folder cannot be read.');
    answers['GET /api/specs/tree'] = aTree({ [WS]: [aSpec('specs/a.md', { title: 'Alpha' })] });
    await press('Try again');
    expect(row('Alpha')).toBeTruthy();
  });
});
