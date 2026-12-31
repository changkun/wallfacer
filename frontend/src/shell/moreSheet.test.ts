// The rest of the navigation of a phone, behind More.
import { beforeEach, describe, expect, it } from 'vitest';
import type { ServerConfig, Task, Workspace } from '../api/types';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import { settingsWith } from '../../tests/models';
import { aWorkspace, control, key, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { aTask } from '../../tests/task';
import AppLayout from './AppLayout.vue';

const app = { ...aWorkspace('one', ['/srv/app']).workspace, name: 'app' };
const site = { ...aWorkspace('two', ['/srv/site']).workspace, name: 'site' };
const repository = { path: '/srv/app', name: 'app', is_git_repo: true, branch: 'main', has_remote: true, ahead_count: 0, behind_count: 2, behind_main_count: 0 };

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  windowIs(390);
  openWorkspace('one', ['/srv/app']);
});
/** One that is fading is no longer a part of the page. */
const sheet = () => document.querySelector<HTMLElement>('.app-dialog:not(.leaving) > [role="dialog"]');
const pages = () => [...sheet()!.querySelectorAll('nav a')].map((a) => a.getAttribute('aria-label') ?? wordsOf(a as HTMLElement));

/** The console on a phone, with the sheet open. */
async function more<Call extends string>({ at = '/board', config = {} as Partial<ServerConfig>, tasks = [] as Task[], answers = undefined as Answers<Call> | undefined } = {}) {
  const settings = { ...settingsWith(), ...config } as ServerConfig;
  const server = serve({ 'GET /api/workspaces': { workspaces: [app, site], folder_window: false }, 'GET /api/config': settings, 'GET /tasks': [], 'GET /git/status': [repository], 'GET /api/team/boards': { boards: [] } }, answers);
  useTaskStore().replace(tasks);
  const page = await show(AppLayout, { pinia, at });
  await press(/^More/, document.querySelector('nav[aria-label="Main pages"]')!);
  return { server, ...page };
}

describe('the sheet behind More', () => {
  it('has the pages that the bar below it has not, each with one press', async () => {
    const { router } = await more();
    expect(pages()).toEqual(['Ideas', 'Library', 'Shipping', 'Settings', 'Docs']);
    await press('Ideas', sheet()!);
    expect(router.currentRoute.value.path).toBe('/notes');
    expect(sheet()).toBeNull();
  });

  it('has the workspace as its title, which leads to the others', async () => {
    await more();
    const title = sheet()!.querySelector<HTMLElement>('h2')!;
    expect(wordsOf(title)).toMatch(/app$/);
    await press('Workspace: app', title);
    expect(document.querySelector('[role="dialog"][aria-label="Workspaces"]')).not.toBeNull();
  });

  it.each([['/files', 'Library'], ['/artifacts', 'Library'], ['/whiteboard', 'Ideas'], ['/shipping', 'Shipping'], ['/settings?tab=agents', 'Settings'], ['/settings?tab=analytics', 'Settings']])('marks for %s the entry that leads there: %s', async (at, name) => {
    await more({ at });
    expect([...sheet()!.querySelectorAll('[aria-current="page"]')].map((e) => wordsOf(e as HTMLElement))).toEqual([name]);
  });

  it('marks the page that is open, and closes with a press on it as well', async () => {
    await more({ at: '/notes' });
    const current = sheet()!.querySelector('[aria-current="page"]')!;
    expect(wordsOf(current as HTMLElement)).toBe('Ideas');
    await press('Ideas', sheet()!);
    expect(sheet()).toBeNull();
  });

  it('leads to the search', async () => {
    await more();
    await press('Search', sheet()!);
    expect(document.querySelector('[role="dialog"][aria-label="Search"]')).not.toBeNull();
    expect(useUiStore().showMore).toBe(false);
  });

  it('begins a chat', async () => {
    const { router } = await more();
    await press('New chat', sheet()!);
    expect([router.currentRoute.value.path, router.currentRoute.value.query.chat, sheet()]).toEqual(['/chat', 'new', null]);
  });

  it('says what runs, and leads to it', async () => {
    const { router } = await more({ at: '/plan', tasks: [aTask({ id: 'a', title: 'Greet', status: 'in_progress' }), aTask({ id: 'b', title: 'Wave' })] });
    expect(textsIn(sheet()!.querySelector('[role="group"][aria-label="Running"]')!)).toBe('Running Greet Running');
    await press(/^Greet/, sheet()!);
    expect(router.currentRoute.value.fullPath).toContain('/board?task=a');
  });

  it('has the commits to sync', async () => {
    const { server } = await more({ answers: { 'POST /git/sync': { got: 2 } } });
    await press(/: pull 2 commits/, sheet()!);
    expect(server.sent('POST /git/sync')).toHaveLength(1);
  });

  it('leads to another workspace, and closes when that is open', async () => {
    await more({ answers: { 'POST /api/workspaces/two/open': aWorkspace('two', ['/srv/site']) } });
    await press('Workspace: app', sheet()!);
    await press(/^site/, document.querySelector('[role="dialog"][aria-label="Workspaces"]')!);
    await settle();
    expect(useWorkspacesStore().activeId).toBe('two');
    expect(sheet()).toBeNull();
  });

  it('leads to a newer version', async () => {
    const { router } = await more({ config: { newer: { version: '0.9.0', page: '' } } });
    await press(/^Update/, sheet()!);
    expect(router.currentRoute.value.fullPath).toContain('/settings?tab=about');
  });

  it('is opened by the search for the folder of another workspace, and closes with the menu', async () => {
    const server = serve({ 'GET /api/workspaces': { workspaces: [app, site], folder_window: false }, 'GET /tasks': [], 'GET /api/team/boards': { boards: [] } });
    await show(AppLayout, { pinia, at: '/board' });
    expect(server.sent('GET /api/workspaces')).toHaveLength(1);
    useUiStore().openFolder();
    await settle();
    expect(server.sent('GET /api/workspaces'), 'another window may have changed them').toHaveLength(2);
    const menu = document.querySelector('[role="dialog"][aria-label="Workspaces"]')!;
    const field = menu.querySelector('input')!;
    expect(document.activeElement).toBe(field);
    // What comes later in the document lies above.
    expect(sheet()!.compareDocumentPosition(menu) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await key(field, 'Escape');
    expect(sheet()).toBeNull();
  });

  describe('where the server has a sign-in', () => {
    const ada = { sub: 'u1', principal_id: 'u1', email: 'ada@example.com', name: 'Ada Lovelace', avatar_url: '', initials: 'AL', org_id: '', org_name: '', roles: [], orgs: [] };

    it('names who is signed in, and signs them out', async () => {
      await more({ config: { auth_enabled: true }, answers: { 'GET /api/me': ada } });
      await press('Ada Lovelace. Personal', sheet()!);
      const menu = document.querySelector<HTMLElement>('[role="dialog"][aria-label="Ada Lovelace"]')!;
      expect([...menu.querySelectorAll('a, button')].map((c) => wordsOf(c as HTMLElement)), 'the pages are in the sheet').toEqual(['Sign out']);
    });

    it('signs in with one press', async () => {
      const code = { user_code: 'ABCD-1234', verification_uri: 'https://auth.example/device', verification_uri_complete: '', expires_in: 600 };
      await more({ config: { auth_enabled: true }, answers: { 'GET /api/me': new Refusal(401, 'not signed in'), 'POST /api/auth/device/start': code, 'POST /api/auth/device/cancel': null } });
      await press('Sign in', sheet()!);
      expect(document.querySelector('.device-code')?.textContent).toContain('ABCD-1234');
      await press('Cancel');
    });
  });

  it('has only the settings and the docs while there is no workspace', async () => {
    openWorkspace('');
    serve({ 'GET /api/workspaces': { workspaces: [], folder_window: false }, 'GET /tasks': [] });
    await show(AppLayout, { pinia, at: '/board' });
    useUiStore().showMore = true;
    await settle();
    expect(pages()).toEqual(['Settings', 'Docs']);
    expect(() => control('Search', sheet()!)).toThrow();
    expect((useWorkspacesStore().workspaces as Workspace[])).toEqual([]);
  });
});
