// Opening a folder: in the menu of workspaces, from the search and on the first
// page. The folder window is always a stand-in for the answer of the server.
import { beforeEach, describe, expect, it } from 'vitest';
import type { Workspace } from '../api/types';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { useToastStore } from '../ui/toast';
import { anOrganization, chess, joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, wordsOf, type Said } from '../../tests/page';
import FirstRunPage from './FirstRunPage.vue';
import WhoseWorkspace from './WhoseWorkspace.vue';
import WorkspaceMenu from './WorkspaceMenu.vue';

const all = [
  { id: 'one', name: 'app', folders: ['/Users/me/app'] },
  { id: 'two', name: 'site', folders: ['/Users/me/work/shop'] },
  { id: 'three', name: 'docs', folders: ['/srv/manual'] },
] as Workspace[];
const list = (folder_window: boolean) => ({ 'GET /api/workspaces': { workspaces: all, folder_window }, 'GET /api/team/boards': { boards: [] } });
/** The menu asks for these, the first one before it opens. */
const ASKED = ['GET /api/organizations', 'GET /api/workspaces', 'GET /api/organizations', 'GET /api/team/boards'];
const opened = aWorkspace('new', ['/Users/me/new']);
const noWindow = new Refusal(501, 'no desktop', 'folder_picker_unavailable');

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', all[0].folders);
  useWorkspacesStore().workspaces = [...all];
});
const showMenu = () => show(WorkspaceMenu, { pinia, props: { collapsed: false } });
const openMenu = async () => {
  const page = await showMenu();
  await press(/^Workspace: app/);
  return page;
};
const field = () => document.querySelector<HTMLInputElement>('[role="combobox"]')!;
const rows = () => [...document.querySelectorAll('[role="option"]')].map(wordsOf);
const selected = () => wordsOf(document.querySelector('[aria-selected="true"]')!);
const isOpen = () => document.querySelector('.workspace-panel') !== null;

describe('the menu of workspaces', () => {
  it('has the focus in its field, and all workspaces with the last one first', async () => {
    serve(list(true));
    await openMenu();
    expect(document.activeElement).toBe(field());
    expect(rows()).toEqual(['app', 'site', 'docs', 'New project…', 'Open folder…']);
  });

  it('finds a workspace by its name and by its path', async () => {
    serve(list(true));
    await openMenu();
    await fill(field(), 'SIT');
    expect(rows()).toEqual(['site', 'Open folder…']);
    await fill(field(), 'manual');
    expect(rows()).toEqual(['docs', 'Open folder…']);
    await fill(field(), '~/work');
    expect(rows()).toEqual(['Open ~/work', 'site', 'Open folder…']);
  });

  it('says when nothing is found, and Enter does nothing then', async () => {
    const server = serve(list(true));
    await openMenu();
    await fill(field(), 'zebra');
    expect(document.body.textContent).toContain('No matching workspaces.');
    await key(field(), 'Enter');
    expect(server.calls.map((c) => c.call)).toEqual(ASKED);
    expect(isOpen()).toBe(true);
  });

  it('goes through the rows with the arrows, round the ends, and opens one on Enter', async () => {
    const server = serve({ ...list(true), 'POST /api/workspaces/two/open': aWorkspace('two', all[1].folders), 'GET /tasks': [] });
    await openMenu();
    expect(selected()).toBe('app');
    await key(field(), 'ArrowUp');
    expect(selected()).toBe('Open folder…');
    await key(field(), 'ArrowDown');
    await key(field(), 'ArrowDown');
    expect(document.getElementById(field().getAttribute('aria-activedescendant')!)!.textContent).toContain('site');
    await key(field(), 'Enter');
    expect(server.sent('POST /api/workspaces/two/open')).toHaveLength(1);
    expect(isOpen()).toBe(false);
  });

  it('closes on Escape and gives the focus back', async () => {
    serve(list(true));
    await showMenu();
    control(/^Workspace: app/).focus();
    await press(/^Workspace: app/);
    await key(field(), 'Escape');
    expect(isOpen()).toBe(false);
    expect(document.activeElement).toBe(control(/^Workspace: app/));
  });

  it('leaves Enter to the input method while a word is composed', async () => {
    const server = serve(list(true));
    await openMenu();
    await fill(field(), '/srv/new');
    await key(field(), 'Enter', { isComposing: true });
    expect(server.calls.map((c) => c.call)).toEqual(ASKED);
  });

  it('opens the folder of a path that is typed', async () => {
    const server = serve({ ...list(true), 'POST /api/workspaces/open': opened, 'GET /tasks': [] });
    const { router } = await openMenu();
    await fill(field(), ' ~/new ');
    expect(selected()).toBe('Open ~/new');
    await key(field(), 'Enter');
    expect(server.sent('POST /api/workspaces/open')).toEqual([{ path: '~/new' }]);
    expect(useWorkspacesStore().activeId).toBe('new');
    expect(isOpen()).toBe(false);
    // Its board has nothing on it.
    expect(router.currentRoute.value.path).toBe('/chat');
  });

  it('stays on the page when the folder has a workspace already', async () => {
    serve({ ...list(true), 'POST /api/workspaces/open': aWorkspace('two', all[1].folders), 'GET /tasks': [] });
    const { router } = await openMenu();
    await fill(field(), '/Users/me/work/shop');
    await key(field(), 'Enter');
    expect(useWorkspacesStore().activeId).toBe('two');
    expect(router.currentRoute.value.path).toBe('/board');
  });

  it('says below the field what is wrong with a path, until it is changed', async () => {
    serve({ ...list(true), 'POST /api/workspaces/open': new Refusal(400, 'There is no folder at this path.', 'folder_not_found') });
    await openMenu();
    await fill(field(), '/srv/none');
    await key(field(), 'Enter');
    expect(alerts()).toEqual(['The folder was not opened. There is no folder at this path.']);
    expect(field().value).toBe('/srv/none');
    expect(field().getAttribute('aria-invalid')).toBe('true');
    expect(useToastStore().toasts).toEqual([]);
    await fill(field(), '/srv/non');
    expect(alerts()).toEqual([]);
  });

  it('opens the folder that is chosen in the folder window', async () => {
    const server = serve({ ...list(true), 'POST /api/workspaces/pick-folder': { path: '/Users/me/new/' }, 'POST /api/workspaces/open': opened, 'GET /tasks': [] });
    await openMenu();
    await press('Open folder…');
    expect(server.sent('POST /api/workspaces/open')).toEqual([{ path: '/Users/me/new/' }]);
    expect(isOpen()).toBe(false);
  });

  it('stays as it is when the folder window is closed without a choice', async () => {
    const server = serve({ ...list(true), 'POST /api/workspaces/pick-folder': { cancelled: true } });
    await openMenu();
    await press('Open folder…');
    expect(server.sent('POST /api/workspaces/open')).toEqual([]);
    expect(isOpen()).toBe(true);
    expect(alerts()).toEqual([]);
  });

  it('has no row for the folder window where there is none, and asks for the path in its field', async () => {
    serve(list(false));
    await showMenu();
    useUiStore().openFolder();
    await settle();
    expect(rows()).toEqual(['app', 'site', 'docs', 'New project…']);
    expect(field().placeholder).toBe('Search or enter a folder path');
    expect(document.activeElement).toBe(field());
    await fill(field(), '~/work');
    expect(rows()).toEqual(['Open ~/work', 'site']);
  });

  it('goes on in its field when the window turns out to be missing', async () => {
    serve({ ...list(true), 'POST /api/workspaces/pick-folder': noWindow });
    await openMenu();
    field().blur();
    await press('Open folder…');
    expect(rows()).toEqual(['app', 'site', 'docs', 'New project…']);
    expect(document.activeElement).toBe(field());
    expect(alerts()).toEqual([]);
  });

  it('opens from the search and goes on to the folder window', async () => {
    const server = serve({ ...list(true), 'POST /api/workspaces/pick-folder': { cancelled: true } });
    await showMenu();
    useUiStore().openFolder();
    await settle();
    expect(isOpen()).toBe(true);
    expect(server.sent('POST /api/workspaces/pick-folder')).toHaveLength(1);
    // Also when the menu is open already.
    useUiStore().openFolder();
    await settle();
    expect(server.sent('POST /api/workspaces/pick-folder')).toHaveLength(2);
    // Only once: the next time the menu is only a menu.
    await key(field(), 'Escape');
    await press(/^Workspace: app/);
    expect(server.sent('POST /api/workspaces/pick-folder')).toHaveLength(2);
  });
});

describe('the first page', () => {
  const path = () => document.querySelector<HTMLInputElement>('input')!;
  beforeEach(() => { openWorkspace(''); });

  it('asks for a folder, and opens the one that is chosen', async () => {
    useWorkspacesStore().workspaces = [];
    const server = serve({ 'POST /api/workspaces/pick-folder': { path: '/Users/me/new' }, 'POST /api/workspaces/open': opened, 'GET /tasks': [] });
    const { host } = await show(FirstRunPage, { pinia });
    expect(host.querySelector('h1')!.textContent).toBe('Open a folder to get started');
    expect(host.textContent).not.toContain('Recent');
    await press('Open folder…');
    expect(server.sent('POST /api/workspaces/open')).toEqual([{ path: '/Users/me/new' }]);
    expect(useWorkspacesStore().activeId).toBe('new');
  });

  it('offers the repository that Wallfacer was started in, unless it has a workspace', async () => {
    const store = useWorkspacesStore();
    store.workspaces = [];
    store.startedIn = '/Users/me/new';
    const server = serve({ 'POST /api/workspaces/open': opened, 'GET /tasks': [] });
    const { router } = await show(FirstRunPage, { pinia });
    expect(control('Open another folder…')).toBeTruthy();
    await press('Open ~/new');
    expect(server.sent('POST /api/workspaces/open')).toEqual([{ path: '/Users/me/new' }]);
    expect(router.currentRoute.value.path).toBe('/chat');
    store.workspaces = [opened.workspace as Workspace];
    await settle();
    expect(() => control('Open ~/new')).toThrow();
  });

  it('opens a path that is typed, or says what is wrong with it', async () => {
    let answer: Said<'POST /api/workspaces/open'> = new Refusal(400, 'This path leads to a file.', 'folder_is_file');
    const server = serve({ 'POST /api/workspaces/open': () => answer, 'GET /tasks': [] });
    await show(FirstRunPage, { pinia });
    expect((control('Open') as HTMLButtonElement).disabled).toBe(true);
    await fill(path(), '~/notes.txt');
    await press('Open');
    expect(alerts()).toEqual(['The folder was not opened. This path leads to a file.']);
    answer = opened;
    await fill(path(), '~/new');
    await press('Open');
    expect(alerts()).toEqual([]);
    expect(server.sent('POST /api/workspaces/open')).toEqual([{ path: '~/notes.txt' }, { path: '~/new' }]);
  });

  it('asks for the path where there is no folder window', async () => {
    serve({ 'POST /api/workspaces/pick-folder': noWindow });
    const { host } = await show(FirstRunPage, { pinia });
    await press('Open folder…');
    expect(() => control('Open folder…')).toThrow();
    expect(host.textContent).toContain('Enter the path of a folder');
    expect(document.activeElement).toBe(path());
  });

  it('lists the workspaces there are', async () => {
    const server = serve({ 'POST /api/workspaces/two/open': aWorkspace('two', all[1].folders), 'GET /tasks': [] });
    const { host } = await show(FirstRunPage, { pinia });
    expect(host.textContent).toContain('Recent');
    expect(host.textContent).toContain('~/work/shop');
    await press(/^site/);
    expect(server.calls[0].call).toBe('POST /api/workspaces/two/open');
  });

  it('leads to the settings of a workspace that has no folder, to give it one', async () => {
    useWorkspacesStore().workspaces = [all[0], { ...all[1], folders: [] }];
    serve({});
    const { router } = await show(FirstRunPage, { pinia });
    await press(/^site/);
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=workspace&of=two');
  });
});

describe('a folder of a new workspace, with several organizations', () => {
  const needed = new Refusal(409, 'Say to whom it belongs.', 'workspace_organization_needed');
  const Page = { components: { FirstRunPage, WhoseWorkspace }, template: '<FirstRunPage /><WhoseWorkspace />' };
  const whose = () => document.querySelector('[role="dialog"]');

  it('is given to one of them, or to nobody', async () => {
    const server = serve({
      ...list(false), 'GET /api/organizations': joined([anOrganization(), chess()]), 'GET /tasks': [],
      'POST /api/workspaces/open': (body: { organization?: string }) => (body.organization === undefined ? needed : opened),
    });
    const { router } = await show(Page, { pinia });
    await fill(document.querySelector('input')!, '/Users/me/new');
    await press('Open');
    expect(alerts()).toEqual([]);
    expect([...whose()!.querySelectorAll('.row')].map(wordsOf)).toEqual(['Acme', 'Chess club', 'Only you']);
    expect(whose()!.textContent).toContain('~/new');
    await press('Chess club');
    expect(server.sent('POST /api/workspaces/open')).toEqual([{ path: '/Users/me/new' }, { path: '/Users/me/new', organization: chess().id }]);
    expect(whose()).toBeNull();
    expect(router.currentRoute.value.path).toBe('/chat');
  });

  it('is not opened when the question is left, and says why it was not', async () => {
    serve({ ...list(false), 'GET /api/organizations': joined([anOrganization(), chess()]), 'POST /api/workspaces/open': (body: { organization?: string }) => (body.organization === undefined ? needed : new Refusal(422, 'The folder is gone.')) });
    await show(Page, { pinia });
    await fill(document.querySelector('input')!, '/Users/me/new');
    await press('Open');
    await press('Only you');
    expect(alerts()).toEqual(['The folder was not opened. The folder is gone.']);
    await press('Close');
    expect(whose()).toBeNull();
    expect(useWorkspacesStore().activeId).toBe('one');
  });
});
