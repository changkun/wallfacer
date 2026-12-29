// The settings of a workspace as pages: which there are, whose they are, and what is saved.
import { beforeEach, describe, expect, it } from 'vitest';
import type { Workspace } from '../../api/types';
import type { WorkspacePage } from '../../lib/links';
import { useOpenWorkspaceStore } from '../../stores/openWorkspace';
import { useWorkspacesStore } from '../../stores/workspaces';
import { anOrganization, joined } from '../../../tests/organizations';
import { alerts, aWorkspace, control, field, fill, later, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers } from '../../../tests/page';
import { goTo, openPage, pagesOf, Settings, showSettings } from '../../../tests/settings';

const named = (id: string, name: string, folders: string[]): Workspace => ({ ...aWorkspace(id, folders).workspace, name });
const one = named('one', 'app', ['/Users/me/app']);
const two = named('two', 'site', ['/Users/me/site']);
const empty = named('three', 'old', []);
const PUT = 'PUT /api/workspaces/two';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', one.folders);
  useWorkspacesStore().workspaces = [{ ...one }, { ...two }, { ...empty }];
});
/** Opens a page of the second workspace, while the first is on screen. */
async function settings<Call extends string>(page: WorkspacePage, answers?: Answers<Call>, of: string | undefined = 'two') {
  const server = serve({ 'GET /api/organizations': joined([]), 'GET /shipping/proposals': { proposals: [] }, 'GET /hooks': { files: [] } }, answers);
  return { ...await showSettings(pinia, page, of), server };
}
const heading = () => document.querySelector('h1')?.textContent;
const question = () => document.querySelector('[role="alertdialog"]')!;

describe('the pages', () => {
  it('are in a group with the name of the workspace, and those without anything on them are not there', async () => {
    const { router } = await settings('workspace', {}, '');
    expect(pagesOf('app')).toEqual(['General', 'Hooks', 'Shipping', 'Analytics']);
    expect([...document.querySelectorAll('nav[aria-label="Settings"] h2')].map(wordsOf)).toEqual(['Preferences', 'app', 'Connections', 'This computer']);
    await press('Shipping');
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=shipping');
    expect([heading(), openPage()]).toEqual(['Shipping', ['app', 'Shipping']]);
    router.back();
    await settle();
    expect(openPage()).toEqual(['app', 'General']);
  });

  it('have Linear and the team only where there are some', async () => {
    openWorkspace('one', one.folders, { linear: true });
    await settings('workspace', { 'GET /api/organizations': joined([anOrganization()]) });
    // What another workspace costs is not known here.
    expect(pagesOf('site')).toEqual(['General', 'Hooks', 'Shipping', 'Team', 'Linear teams']);
    expect(pagesOf('app')).toBeUndefined();
  });

  it('are only the first for a workspace without a folder, whichever is asked for', async () => {
    await settings('hooks', {}, 'three');
    expect(pagesOf('old')).toEqual(['General']);
    expect(openPage()).toEqual(['old', 'General']);
    // The first thing that it needs is a folder.
    expect(field('Folder path')).toBeTruthy();
  });

  it('are of no workspace while none is there', async () => {
    openWorkspace('');
    useWorkspacesStore().workspaces = [];
    const { router } = await settings('workspace', {}, '');
    expect([...document.querySelectorAll('nav[aria-label="Settings"] h2')].map(wordsOf)).toEqual(['Preferences', 'Connections', 'This computer']);
    expect(document.querySelector('main')!.textContent).toContain('No workspace open');
    await router.push('/settings?tab=analytics');
    expect(document.querySelector('main')!.textContent).toContain('No workspace open');
  });

  it('never have another workspace in the place of one that is not there', async () => {
    await settings('workspace', {}, 'gone');
    expect(document.querySelector('main')!.textContent).toContain('Workspace not found');
    expect(() => field('Name')).toThrow();
  });

  it('stay those of the workspace that the address names, and become those of the next one where it names none', async () => {
    const { router } = await settings('workspace');
    goTo('site', 'Hooks');
    await settle();
    expect(router.currentRoute.value.fullPath).toBe('/settings?tab=hooks&of=two');
    await press('Models');
    await press('Shipping');
    expect(openPage()).toEqual(['site', 'Shipping']);
    await router.push('/settings?tab=workspace');
    expect((field('Name') as HTMLInputElement).value).toBe('app');
    openWorkspace('two', two.folders, { workspace: two });
    await settle();
    expect((field('Name') as HTMLInputElement).value).toBe('site');
  });

  it('wait for whom the workspace belongs to when a link leads to the team', async () => {
    const { answer, give } = later<ReturnType<typeof joined>>();
    await settings('team', { 'GET /api/organizations': () => answer });
    expect(openPage()).toEqual(['site', 'Team']);
    give(joined([]));
    await settle();
    expect(openPage()).toEqual(['site', 'General']);
  });

  it('have the team from the start where the workspace belongs to one', async () => {
    const { answer, give } = later<ReturnType<typeof joined>>();
    useWorkspacesStore().workspaces = [{ ...one }, { ...two, organization: anOrganization().id }];
    await settings('workspace', { 'GET /api/organizations': () => answer });
    expect(pagesOf('site')).toContain('Team');
    give(joined([]));
    await settle();
    expect(pagesOf('site')).not.toContain('Team');
  });

  it('name the workspace on a phone, where the list is not beside them', async () => {
    windowIs(390);
    const { router } = await settings('hooks');
    expect(textsIn(document.querySelector('main header')!)).toBe('Hooks site');
    // The first page has the name in its field.
    await router.push('/settings?tab=workspace&of=two');
    await settle();
    expect(textsIn(document.querySelector('main header')!)).toBe('General');
  });
});

it('is what another window has made of it, and what is being typed stays', async () => {
  await settings('hooks', {}, '');
  await press('Add hook');
  const command = field('Command') as HTMLInputElement;
  command.value = 'make ch';
  command.dispatchEvent(new Event('input'));
  const open = useOpenWorkspaceStore();
  open.tell({ ...open.state!, workspace: named('one', 'renamed', [...one.folders, '/Users/me/lib']) });
  await settle();
  expect(command.value).toBe('make ch');
  expect(document.contains(command)).toBe(true);
  goTo('renamed', 'General');
  await settle();
  expect((field('Name') as HTMLInputElement).value).toBe('renamed');
  expect(control('Remove /Users/me/lib')).toBeTruthy();
});

it('saves the name for the workspace that the page is about', async () => {
  const { server } = await settings('workspace', { [PUT]: (body: object) => ({ ...two, ...body }) });
  await fill(field('Name'), ' shop ');
  expect(server.calls.filter((c) => c.call.startsWith('PUT'))).toMatchObject([{ call: PUT, body: { name: 'shop' } }]);
  expect(pagesOf('shop')).toBeTruthy();
});

it('saves a limit, and shows the one of the settings while there is none', async () => {
  const { server } = await settings('workspace', {
    'GET /api/env': { max_parallel_tasks: 3, max_test_parallel_tasks: 2 }, 'PUT /api/workspaces/two': (body: Partial<Workspace>) => ({ ...two, ...body }),
  });
  const rows = () => [...document.querySelectorAll('main label.row')].slice(1, 4).map((row) => `${textsIn(row)} (${row.querySelector('input')!.placeholder})`);
  expect(rows()).toEqual(['Parallel tasks (3)', 'Parallel tests (2)', 'Turns without you before a pause (5)']);
  await fill(field('Parallel tasks'), '0');
  expect(rows()[0]).toBe('Parallel tasks Saved No limit (3)');
  await fill(field('Parallel tasks'), '');
  expect(rows()[0]).toBe('Parallel tasks Saved (3)');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([{ max_parallel: 0 }, { max_parallel: null }]);
});

it('sets and edits the start command', async () => {
  const { server } = await settings('hooks', { 'PUT /api/workspaces/two': (body: object) => ({ ...two, ...body }) });
  await press('Add start command');
  await fill(field('Start command'), 'make dev');
  await press('Save');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([{ programs: [{ name: 'app', folder: two.folders[0], within: '', start: 'make dev', variables: '' }] }]);
  expect(document.querySelector('.programs code')!.textContent).toBe('make dev');
  expect(control('Edit start command')).toBeTruthy();
});

it('saves how long tasks talk without a person', async () => {
  const { server } = await settings('workspace', { 'PUT /api/workspaces/two': two });
  await fill(field('Turns without you before a pause'), '8');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([{ max_turns_alone: 8 }]);
});

it('keeps from the agents that there are notes', async () => {
  const { server } = await settings('workspace', { 'PUT /api/workspaces/two': () => ({ ...two, notes_hidden: true }) });
  await press('Share notes with agents');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([{ notes_hidden: true }]);
  expect(control('Share notes with agents').getAttribute('aria-checked')).toBe('false');
});

it('keeps what was typed and says so when it is no number', async () => {
  const { server } = await settings('workspace');
  const tasks = field('Parallel tasks') as HTMLInputElement;
  await fill(tasks, 'two');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([]);
  expect(tasks.value).toBe('two');
  expect(alerts()).toEqual(['Not saved. Enter a whole number of 0 or more, or leave it empty.']);
});

it('says when a change was not saved', async () => {
  await settings('workspace', { 'PUT /api/workspaces/two': new Refusal(409, 'That name is taken.') });
  const name = field('Name') as HTMLInputElement;
  await fill(name, 'app');
  expect(alerts().join()).toContain('That name is taken.');
  expect(name.value).toBe('app');
});

it('adds a folder, and says so beside the field when that is not possible', async () => {
  const { server } = await settings('workspace', {
    'PUT /api/workspaces/two': ({ folders }: { folders: string[] }) => ({
      '~/lib': named('two', 'site', ['/Users/me/lib', '/Users/me/site']), '~/site': two,
    })[folders.at(-1)!] ?? new Refusal(400, 'There is no folder at this path.', 'folder_not_found'),
  });
  expect(() => field('Folder path'), 'there is a field only while one is added').toThrow();
  await press('Add folder');
  const path = field('Folder path') as HTMLInputElement;
  expect(document.activeElement).toBe(path);
  const add = async (text: string) => { await fill(path, text); await press('Add'); };
  await add('~/none');
  expect(alerts()).toEqual(['The folder was not added. There is no folder at this path.']);
  expect(path.value).toBe('~/none');
  await add('~/site');
  expect(alerts()).toEqual(['The folder was not added. This folder is already in the workspace.']);
  await add('~/lib');
  expect(alerts()).toEqual([]);
  expect(() => field('Folder path')).toThrow();
  expect(document.activeElement).toBe(control('Add folder'));
  expect(control('Remove /Users/me/lib')).toBeTruthy();
  expect(server.sent('PUT /api/workspaces/two').at(-1)).toEqual({ folders: ['/Users/me/site', '~/lib'] });
});

it('has the way from a finished task to a release, and saves each change of a step', async () => {
  const { server } = await settings('shipping', { 'PUT /api/workspaces/two': ({ shipping }: Partial<Workspace>) => ({ ...two, shipping }) });
  await press(/^Merge/);
  await press(/^Push/);
  await press(/^Release/);
  await press(/^Version tag/);
  await fill(field('Release command'), 'make release V={version}');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([
    { shipping: { land: 'push', release: 'none', command: '' } },
    { shipping: { land: 'push', release: 'tag', command: '' } },
    { shipping: { land: 'push', release: 'tag', command: 'make release V={version}' } },
  ]);
  // Only the repositories of the workspace that is open can be asked.
  expect(server.calls.map((c) => c.call)).not.toContain('GET /shipping/proposals');
  expect(() => control('Override for a repository')).toThrow();
});

it('names the files that a person looks at, and has commits say who accepted the work', async () => {
  const { server } = await settings('shipping', { 'PUT /api/workspaces/two': (patch: Partial<Workspace>) => (patch.look_at?.includes('../else') ? new Refusal(422, 'One of the paths names nothing.') : { ...two, ...patch, look_at: ['db/'] }) });
  const paths = field('Files a person must review') as HTMLTextAreaElement;
  await fill(paths, ' db/ \n\n');
  expect(paths.value).toBe('db/');
  await fill(paths, 'db/\n../else');
  expect(alerts().join()).toContain('One of the paths names nothing.');
  expect(paths.value).toBe('db/\n../else');
  await press('Record approval in commits');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([{ look_at: [' db/ ', '', ''] }, { look_at: ['db/', '../else'] }, { recorded: true }]);
  expect(control('Record approval in commits').getAttribute('aria-checked')).toBe('true');
});

it('names the teams in Linear whose issues are offered', async () => {
  openWorkspace('one', one.folders, { linear: true });
  let taken = false;
  useWorkspacesStore().workspaces = [{ ...two, linear_teams: ['OLD'] }];
  const { server } = await settings('linear-teams', {
    'GET /api/linear/teams': { teams: [{ key: 'ENG', name: 'Engineering' }, { key: 'OPS', name: 'Operations' }] },
    'PUT /api/workspaces/two': (patch: Partial<Workspace>) => (taken ? { ...two, ...patch } : new Refusal(500, 'The disk is full.')),
  });
  const isOn = (team: string) => control(team).getAttribute('aria-checked') === 'true';
  expect(document.body.textContent).toContain('Issues from1 team');
  await press('Engineering');
  expect(alerts().join()).toContain('The disk is full.');
  expect(isOn('Engineering')).toBe(false);
  taken = true;
  await press('Engineering');
  expect(isOn('Engineering')).toBe(true);
  // A team that the person is in no more can only be taken away.
  await press('You are not in this team');
  expect(server.sent('PUT /api/workspaces/two').slice(1)).toEqual([{ linear_teams: ['OLD', 'ENG'] }, { linear_teams: ['ENG'] }]);
  expect(document.body.textContent).not.toContain('OLD');
  await press('Engineering');
  expect(document.body.textContent).toContain('Issues fromAll teams');
});

it('says when the teams in Linear could not be read', async () => {
  openWorkspace('one', one.folders, { linear: true });
  await settings('linear-teams', { 'GET /api/linear/teams': new Refusal(502, 'Linear did not answer.') });
  expect(alerts().join()).toContain('The teams could not be loaded. Linear did not answer.');
});

it('keeps a command that the server does not take, and says why', async () => {
  const tag = { land: 'here', release: 'tag', command: '' } as const;
  useWorkspacesStore().workspaces = [{ ...two, shipping: tag }];
  await settings('shipping', { 'PUT /api/workspaces/two': new Refusal(422, 'The command needs {version}.') });
  await press(/^Release/);
  await fill(field('Release command'), 'make release');
  expect(alerts().join()).toContain('The command needs {version}.');
  expect((field('Release command') as HTMLInputElement).value).toBe('make release');
});

it('lets one repository differ, and follow the others again', async () => {
  const both = { ...named('two', 'site', ['/srv/api', '/srv/web']), shipping: { land: 'push', release: 'none', command: '' } as const };
  useWorkspacesStore().workspaces = [both];
  const { server } = await settings('shipping', { 'PUT /api/workspaces/two': ({ shipping_of }: Partial<Workspace>) => ({ ...both, shipping_of }) });
  await press('Override for a repository');
  await press(/^web/);
  const web = document.querySelector('section[aria-label="web"]')!;
  await press(/^Merge/, web);
  await press(/^Pull request/, web);
  await press('Use the workspace setup for web');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([
    { shipping_of: { '/srv/web': both.shipping } },
    { shipping_of: { '/srv/web': { ...both.shipping, land: 'pull' } } },
    { shipping_of: {} },
  ]);
  expect(document.querySelector('section[aria-label="web"]')).toBeNull();
});

it('asks before a folder goes that has specs in the app', async () => {
  const both = named('two', 'site', ['/srv/api', '/srv/web']);
  both.specs_at['/srv/web'] = { folder: '', dir: '/kept/specs/web/specs', kept: 2 };
  useWorkspacesStore().workspaces = [both];
  const { server } = await settings('workspace', { 'PUT /api/workspaces/two': two });
  await press('Remove /srv/web');
  expect(alerts()).toEqual([expect.stringContaining('2 specs in the app will be hidden until you add the folder again.')]);
  expect(server.sent('PUT /api/workspaces/two')).toEqual([]);
  await press('Remove');
  expect(server.sent('PUT /api/workspaces/two')).toEqual([{ folders: ['/srv/api'] }]);
});

it('says how many specs a deleted workspace takes along, without those that another one has', async () => {
  const both = named('two', 'site', ['/srv/api', '/srv/web']);
  for (const folder of both.folders) both.specs_at[folder] = { folder: '', dir: `/kept/specs/${folder}/specs`, kept: 2 };
  useWorkspacesStore().workspaces = [both, named('one', 'api', ['/srv/api'])];
  await settings('workspace');
  await press(/^Delete workspace/);
  expect(question().textContent).toContain('its tasks, chats, notes, working copies and 2 specs in the app.');
});

it('never takes the last folder away', async () => {
  await settings('workspace');
  expect(control('Add folder')).toBeTruthy();
  expect(() => control('Remove /Users/me/site')).toThrow();
});

it('asks before a workspace is deleted, and then leaves its page', async () => {
  const { server, router } = await settings('workspace', { 'DELETE /api/workspaces/two': { status: 'ok' } });
  await press('Delete workspace…');
  expect(question().textContent).toContain('Delete workspace site?');
  await press('Cancel', question());
  expect(server.sent('DELETE /api/workspaces/two')).toEqual([]);
  expect(openPage()).toEqual(['site', 'General']);
  await press('Delete workspace…');
  await press('Delete workspace', question());
  expect(server.sent('DELETE /api/workspaces/two')).toHaveLength(1);
  expect(router.currentRoute.value.path).toBe('/board');
});

it('stays on the page of a workspace that was not deleted', async () => {
  const { router } = await settings('workspace', { 'DELETE /api/workspaces/two': new Refusal(409, 'A task is running.') });
  await press('Delete workspace…');
  await press('Delete workspace', question());
  expect(alerts().join()).toContain('The workspace was not deleted. A task is running.');
  expect(router.currentRoute.value.query.of).toBe('two');
});

it('has a control of a page in the focus when a link names it', async () => {
  serve({ 'GET /api/organizations': joined([]) });
  await show(Settings, { pinia, at: '/settings?tab=shipping&of=two#record-approval' });
  expect(document.activeElement).toBe(control('Record approval in commits'));
});
