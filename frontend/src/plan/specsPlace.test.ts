// Where the specs are: the choice in the settings, the move, and what the plan says of it.
import { beforeEach, describe, expect, it } from 'vitest';
import type { SpecsPlace, Workspace } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import WorkspaceDialog from '../shell/WorkspaceDialog.vue';
import { commentsOnFiles } from '../../tests/comments';
import { theText } from '../../tests/files';
import { joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, field, fill, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, wordsOf, type Answers } from '../../tests/page';
import { aSpec, aTree } from '../../tests/specs';
import PlanPage from './PlanPage.vue';

const [API, WEB] = ['/srv/api', '/srv/web'];
const inApp = (kept: number, over: Partial<SpecsPlace> = {}): SpecsPlace => ({ folder: '', dir: '/kept/specs/web-1/specs', kept, ...over });
const inFolder = (repository: string, folder: string): SpecsPlace => ({ folder, dir: `${repository}/${folder}`, kept: 0 });

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

describe('the settings of a workspace', () => {
  const having = (at: Record<string, SpecsPlace>, over: Partial<Workspace> = {}): Workspace => ({ ...aWorkspace('one', Object.keys(at)).workspace, specs_at: at, ...over });
  async function open<Call extends string>(workspace: Workspace, answers: Answers<Call>) {
    const server = serve({ 'GET /api/organizations': joined([]), 'GET /api/workspaces': { workspaces: [workspace], folder_window: true }, 'GET /hooks': { files: [] } }, answers);
    useWorkspacesStore().workspaces = [workspace];
    await show(WorkspaceDialog, { pinia });
    useUiStore().editWorkspaceId = 'one';
    await settle();
    return server;
  }
  const rows = () => [...document.querySelectorAll('.app-dialog .specs-row')].map((row) => textsIn(row));
  const choose = (row: string) => press(/./, document.querySelector(`.specs-row[aria-label="${row}"]`)!);
  const menu = () => [...document.querySelectorAll('[role^="menuitem"]')].map((i) => `${wordsOf(i)}${i.getAttribute('aria-checked') === 'true' ? ' ✓' : ''}`);

  it('have the place of the specs, and a folder of the repository in its place', async () => {
    const server = await open(having({ [WEB]: inApp(0) }), {
      'PUT /api/workspaces/one': ({ specs_of }: Partial<Workspace>) => having({ [WEB]: inFolder(WEB, specs_of![WEB].folder) }, { specs_of }),
    });
    expect(rows()).toEqual(['Specs In the app']);
    await choose('Specs');
    expect(menu()).toEqual(['In the app ✓', 'specs', 'Other folder…']);
    await press('Other folder…');
    await fill(field('Folder'), 'docs/specs');
    await press('Save');
    expect(server.sent('PUT /api/workspaces/one')).toEqual([{ specs_of: { [WEB]: { folder: 'docs/specs' } } }]);
    expect(rows()).toEqual(['Specs docs/specs']);
    await choose('Specs');
    expect(menu()).toEqual(['In the app', 'specs', 'docs/specs ✓', 'Other folder…']);
  });

  it('move specs to the repository, and name the files that are in the way', async () => {
    let free = false;
    const server = await open(having({ [WEB]: inApp(3) }), {
      'POST /api/workspaces/one/move-specs': ({ folder }: { folder: string }) => (free
        ? having({ [WEB]: inFolder(WEB, folder) })
        : new Refusal(409, 'The repository has other files with the same names.', 'specs_files_taken', { files: ['specs/a.md'] })),
    });
    await choose('Specs');
    expect(menu()).toEqual(['In the app ✓', 'Move to repository…']);
    await press('Move to repository…');
    expect((field('Folder') as HTMLInputElement).value).toBe('specs');
    await press('Move 3 specs');
    expect(alerts()).toEqual([expect.stringMatching(/The specs were not moved. The repository has other files with the same names\.\s*specs\/a\.md/)]);
    free = true;
    await fill(field('Folder'), 'design');
    await press('Move 3 specs');
    expect(server.sent('POST /api/workspaces/one/move-specs')).toEqual([{ repository: WEB, folder: 'specs' }, { repository: WEB, folder: 'design' }]);
    expect(rows()).toEqual(['Specs design']);
  });

  it('have one place for several repositories, and rows for those that differ', async () => {
    const now = having({ [API]: inFolder(API, 'specs'), [WEB]: inApp(0) });
    const server = await open(now, { 'PUT /api/workspaces/one': (patch: Partial<Workspace>) => ({ ...now, ...patch }) });
    expect(rows()).toEqual(['Specs In the app', 'api specs']);
    await choose('Specs');
    expect(menu()).toEqual(['In the app ✓', 'specs', 'Other folder…', 'Override for web']);
    await press('Override for web');
    expect(rows()).toEqual(['Specs In the app', 'api specs', 'web In the app']);
    await choose('web');
    await press('Use the workspace setting');
    expect(server.sent('PUT /api/workspaces/one')).toEqual([{ specs_of: { [WEB]: { folder: '' } } }, { specs_of: {} }]);
    expect(rows()).toEqual(['Specs In the app', 'api specs']);
  });
});

describe('the plan', () => {
  async function open(at: SpecsPlace, status = 'drafted') {
    const server = serve({
      'GET /specs/tree': aTree({ [WEB]: [aSpec('specs/local/a.md', { title: 'Alpha', status: status as never })] }),
      'GET /specs/stale-candidates': { candidates: [] },
      'GET /explorer/task-prompts': [],
      'GET /explorer/file': theText('---\ntitle: x\n---\n\nIntro.\n'),
      'GET /api/me': null,
      'GET /api/organizations': joined([], { comments: 'connected' }),
      'GET ': () => useOpenWorkspaceStore().state!,
      'POST /api/workspaces/one/move-specs': () => { moved(); return useOpenWorkspaceStore().state!.workspace; },
    }, commentsOnFiles([]));
    openWorkspace('one', [WEB]);
    const place = useOpenWorkspaceStore().state!.workspace.specs_at;
    const moved = () => { place[WEB] = inFolder(WEB, 'specs'); };
    place[WEB] = at;
    useConfigStore().$patch({ server: { auth_enabled: false } as never });
    await show(PlanPage, { pinia, at: '/plan?spec=specs/local/a.md' });
    return server;
  }
  const page = () => textsIn(document.querySelector('[data-plan-pane]')!);
  const file = () => new URL(document.querySelector<HTMLAnchorElement>('.spec-file a')!.href).searchParams.get('file');

  it('opens the file of a spec, wherever it is', async () => {
    const server = await open(inApp(1));
    expect(server.calls.find((c) => c.call === 'GET /explorer/file')!.query).toEqual({ workspace: WEB, spec: 'specs/local/a.md' });
    expect(page()).toContain('In the app specs/local/a.md');
    expect(file()).toBe('/kept/specs/web-1/specs/local/a.md');
  });
  it('names a spec by its folder in the repository', async () => {
    await open(inFolder(WEB, 'docs/specs'), 'archived');
    expect(page()).toContain('docs/specs/.archive/local/a.md');
    expect(page()).not.toContain('In the app');
    expect(file()).toBe(`${WEB}/docs/specs/.archive/local/a.md`);
  });
  it('offers the move where others cannot see the spec', async () => {
    const server = await open(inApp(1));
    expect(page()).toContain('This spec is only on this computer.');
    await press('Move to repository…');
    await press('Move 1 spec');
    expect(server.sent('POST /api/workspaces/one/move-specs')).toEqual([{ repository: WEB, folder: 'specs' }]);
    expect(page()).not.toContain('only on this computer');
  });
  it('says that the repository has specs that nobody sees', async () => {
    await open(inApp(1, { found: true }));
    expect(page()).toContain('The specs in web/specs are hidden');
    expect(control('Move to repository…')).toBeTruthy();
  });
});
