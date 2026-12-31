// The console while no workspace is open: the page in the place of all others, and the frame
// around it. The folder window is always a stand-in for the answer of the server.
import { beforeEach, describe, expect, it } from 'vitest';
import type { RouteRecordRaw } from 'vue-router';
import type { ServerConfig, Workspace } from '../api/types';
import type { StartedIn } from '../api/types.gen';
import { useWorkspacesStore } from '../stores/workspaces';
import { useUiStore } from '../stores/ui';
import { serveChats } from '../../tests/chat';
import { MODELS, settingsWith } from '../../tests/models';
import { anOrganization, chess, joined } from '../../tests/organizations';
import { alerts, aWorkspace, control, fill, later, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers, type Said } from '../../tests/page';
import { routes } from '../router';
import ConsoleFrame from './ConsoleFrame.vue';

const app = { ...aWorkspace('one', ['/Users/me/app']).workspace, name: 'app' };
const site = { ...aWorkspace('two', ['/Users/me/work/shop']).workspace, name: 'site' };
const old = { ...aWorkspace('three', []).workspace, name: 'old' };
const opened = aWorkspace('new', ['/Users/me/new']);
const found: StartedIn = { folder: '/Users/me/new', branch: 'topic', code: true };
const noWindow = new Refusal(501, 'no desktop', 'folder_picker_unavailable');
const nobody = MODELS.map((a) => ({ ...a, ready: false }));

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('');
});
/** Every page is empty but the first one, which stands in for those that need a workspace. */
const pages = routes.map((r) => ('redirect' in r ? r : { path: r.path, meta: r.meta, component: { template: '<div class="page" />' } })) as RouteRecordRaw[];

interface Start<Call extends string> { started_in?: StartedIn; workspaces?: Workspace[]; folder_window?: boolean; config?: Partial<ServerConfig>; at?: string; answers?: Answers<Call> }
async function start<Call extends string>({ started_in, workspaces = [], folder_window = true, config = {}, at = '/projects/first', answers }: Start<Call> = {}) {
  const chats = serveChats([], {
    'GET /api/workspaces': { workspaces, folder_window, started_in }, 'GET /api/config': { ...settingsWith(), ...config } as ServerConfig,
    'GET /tasks': [], 'GET /api/team/boards': { boards: [] }, 'POST /api/workspaces/open': opened, ...answers,
  });
  const page = await show(ConsoleFrame, { pinia, at, routes: pages });
  await settle();
  return { chats, main: page.host.querySelector('main')!, ...page };
}
const path = () => document.querySelector<HTMLInputElement>('.folder-chooser input');
const said = 'An agent looks through it and proposes three tasks.';

describe('the first page', () => {
  it('has the product, the repository that was found and one button, and says what comes then', async () => {
    const { main } = await start({ started_in: found });
    expect(main.querySelector('h1')!.textContent).toBe('Wallfacer');
    expect(textsIn(main)).toBe(`Wallfacer N new ~/new topic Open ${said} Other folder`);
    expect(path()).toBeNull();
  });

  it('opens it, and an agent looks through it', async () => {
    const { chats, router } = await start({ started_in: found });
    await press('Open new');
    await settle();
    expect(chats.sent('POST /api/workspaces/open')).toEqual([{ path: '/Users/me/new' }]);
    expect(router.currentRoute.value.fullPath).toContain('/projects/first');
    expect(chats.posted().map((m) => m.message)).toEqual(['/next']);
  });

  it.each([
    ['there is no code', { started_in: { ...found, code: false } }],
    ['no model is connected', { started_in: found, config: { models: nobody } }],
  ])('starts no agent while %s, and announces none', async (_, how) => {
    const { chats, main, router } = await start(how);
    expect(main.textContent).not.toContain('agent');
    await press('Open new');
    await settle();
    expect(router.currentRoute.value.path).toBe('/projects/first');
    expect(chats.posted()).toEqual([]);
  });

  it('says below the button why it was not opened', async () => {
    await start({ started_in: found, answers: { 'POST /api/workspaces/open': new Refusal(500, 'The disk is full.') } });
    await press('Open new');
    expect(alerts()).toEqual(['The folder was not opened. The disk is full.']);
  });

  it('asks whose it is where several organizations could have it, and the agent looks then', async () => {
    const needed = new Refusal(409, 'Say to whom it belongs.', 'workspace_organization_needed');
    const { chats } = await start({ started_in: found, answers: {
      'GET /api/organizations': joined([anOrganization(), chess()]),
      'POST /api/workspaces/open': (body: { organization?: string }) => (body.organization === undefined ? needed : opened),
    } });
    await press('Open new');
    expect(chats.posted()).toEqual([]);
    await press('Only you');
    await settle();
    expect(chats.posted().map((m) => m.message)).toEqual(['/next']);
  });

  it('has another folder behind a quiet button: its window, or its path', async () => {
    let answer: Said<'POST /api/workspaces/open'> = new Refusal(400, 'This path leads to a file.', 'folder_is_file');
    const { chats } = await start({ started_in: found, answers: { 'POST /api/workspaces/open': () => answer, 'POST /api/workspaces/pick-folder': { cancelled: true } } });
    await press('Other folder');
    expect(document.activeElement).toBe(path());
    await press('Browse…');
    expect(chats.sent('POST /api/workspaces/pick-folder')).toHaveLength(1);
    await fill(path()!, '~/notes.txt');
    await press('Open');
    expect(alerts()).toEqual(['The folder was not opened. This path leads to a file.']);
    answer = opened;
    await fill(path()!, '~/new');
    await press('Open');
    await settle();
    expect(chats.sent('POST /api/workspaces/open')).toEqual([{ path: '~/notes.txt' }, { path: '~/new' }]);
    expect(chats.posted(), 'nothing announced an agent').toEqual([]);
  });

  it('hides it again', async () => {
    await start({ started_in: found });
    await press('Other folder');
    await press('Other folder');
    expect(path()).toBeNull();
  });

  it('opens the folder window where no repository was found', async () => {
    const { chats, main } = await start({ answers: { 'POST /api/workspaces/pick-folder': { path: '/Users/me/new' } } });
    expect(textsIn(main)).toBe('Wallfacer Open folder… Enter path');
    await press('Open folder…');
    await settle();
    expect(chats.sent('POST /api/workspaces/open')).toEqual([{ path: '/Users/me/new' }]);
    expect(useWorkspacesStore().activeId).toBe('new');
  });

  it('goes on with the path where the window turns out to be missing', async () => {
    const { main } = await start({ answers: { 'POST /api/workspaces/pick-folder': noWindow } });
    await press('Open folder…');
    expect(document.activeElement).toBe(path());
    expect(textsIn(main)).toBe('Wallfacer Open folder… Enter the path of a folder Open');
    expect(alerts()).toEqual([]);
  });

  it('asks for the path only after a press where there is no window', async () => {
    windowIs(390);
    const { main } = await start({ folder_window: false });
    expect(textsIn(main)).toBe('Wallfacer Open folder…');
    await press('Open folder…');
    expect(document.activeElement).toBe(path());
  });

  it.each([[1200, 'new ~/new', 'Recent'], [390, 'Recent', 'new ~/new']])('lists the workspaces there are, %ipx wide', async (width, before, after) => {
    windowIs(width);
    const { main, chats } = await start({ started_in: found, workspaces: [app, site], answers: { 'POST /api/workspaces/{id}/open': new Refusal(500, 'The disk is full.') } });
    const words = textsIn(main);
    expect(words).toContain('Recent A app ~/app S site ~/work/shop');
    expect(words.indexOf(before)).toBeLessThan(words.indexOf(after));
    await press(/^site/);
    expect(chats.calls.at(-1)!.call).toBe('POST /api/workspaces/two/open');
  });

  it('leads to the settings of a workspace that has no folder, to give it one', async () => {
    const { router } = await start({ workspaces: [old] });
    await press(/^old/);
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=workspace&of=three');
  });
});

describe('the frame without a workspace', () => {
  const sidebar = () => document.querySelector<HTMLElement>('aside[aria-label="Navigation"]')!;
  const controls = (el: Element) => [...el.querySelectorAll<HTMLElement>('a, button')].map((c) => c.getAttribute('aria-label') ?? wordsOf(c));

  it('has the product in the place of the workspace, and no pages that would lead nowhere', async () => {
    const { host } = await start({ at: '/board' });
    expect(controls(sidebar())).toEqual(['Wallfacer', 'Back', 'Forward', 'Collapse navigation', 'Account and docs. Personal', 'Settings']);
    expect(host.querySelector('header.topbar'), 'it would name a page that is not there').toBeNull();
    expect(document.title).toBe('Wallfacer');
  });

  it('leads from the settings back to the first page', async () => {
    const { host, router } = await start({ at: '/settings' });
    expect(textsIn(host.querySelector('header.topbar')!)).toBe('Settings');
    await press('Wallfacer', sidebar());
    expect(router.currentRoute.value.path).toBe('/projects/first');
    expect(host.querySelector('.first-run')).not.toBeNull();
  });

  it('is only a button to the settings and the docs on a phone', async () => {
    windowIs(390);
    const { host } = await start({ at: '/board' });
    expect(host.querySelector('nav[aria-label="Main pages"]')).toBeNull();
    expect(controls(host.querySelector('header.topbar')!)).toEqual(['Navigation']);
    expect(textsIn(host.querySelector('header.topbar')!)).toBe('');
    await press('Navigation');
    expect(controls(document.querySelector('.app-dialog')!).filter((c) => c !== 'Close')).toEqual(['Wallfacer', 'Settings', 'Docs']);
  });

  it('is there as usual once one is open, and while it is not known yet', async () => {
    const { answer, give } = later<{ workspaces: Workspace[]; folder_window: boolean }>();
    serve({ 'GET /api/workspaces': () => answer, 'GET /api/config': settingsWith(), 'POST /api/workspaces/one/open': aWorkspace('one', ['/Users/me/app']), 'GET /tasks': [], 'GET /api/team/boards': { boards: [] } });
    const { host } = await show(ConsoleFrame, { pinia, at: '/board', routes: pages });
    expect(controls(sidebar())).toContain('Board');
    expect(textsIn(host.querySelector('header.topbar')!)).toBe('Board');
    expect(host.textContent).not.toContain('No workspace');
    give({ workspaces: [app], folder_window: true });
    await settle();
    expect(control('Workspace: app')).toBeTruthy();
    expect(controls(sidebar())).toContain('Board');
    expect(host.querySelector('.first-run')).toBeNull();
    expect(useUiStore().switchingWorkspace).toBe(false);
  });
});
