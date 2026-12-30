import { afterEach, describe, expect, it, vi } from 'vitest';
import { nextTick } from 'vue';
import type { ServerConfig } from '../api/types';
import type { EnvConfig } from '../api/types.gen';
import { useChatPrefs } from '../chat/prefs';
import { useConfigStore } from '../stores/config';
import { usePrefsStore } from '../stores/prefs';
import { useWorkspacesStore } from '../stores/workspaces';
import { wayBack } from '../ui/bar';
import { useToastStore } from '../ui/toast';
import { alerts, aWorkspace, control, fill, key, openWorkspace, press, Refusal, serve, settle, show, stores, textsIn, windowIs, wordsOf, type Answers } from '../../tests/page';
import { settingsWith } from '../../tests/models';
import { pagesOf } from '../../tests/settings';
import SettingsPage from './SettingsPage.vue';

const ENV: Partial<EnvConfig> = {
  secret_store: 'file', oauth_token: '', api_key: 'sk-a...1234', base_url: '', openai_api_key: '', openai_base_url: '', xai_api_key: '',
  model: '', review_model: '', small_model: '', max_parallel_tasks: 7, max_agents: 0, agent_nice: 10,
  keep_awake: true, look_for_updates: true, notify_waiting: false, notify_failing: false, notify_production: false, notify_day: { at: '' }, shows_notices: false,
};
const CONFIG = { autoimplement: false, autosubmit: false, workspaces: [], models: [] };

/** A server that keeps the settings it is sent. */
async function open<Call extends string>(at = '/settings', answers?: Answers<Call>) {
  const env = { ...ENV };
  const config: Partial<ServerConfig> = { ...CONFIG };
  const server = serve({
    'GET /api/env': () => ({ ...env }),
    'PUT /api/env': (body: Partial<EnvConfig>) => { Object.assign(env, body); },
    'GET /api/config': () => ({ ...config }),
    'GET /api/storage': { bytes: 0, tasks: 0 },
    'GET /api/backup': { folder: '', daily: false, making: false, restore: '' },
  }, answers);
  const pinia = stores();
  useConfigStore().server = { ...CONFIG } as unknown as ServerConfig;
  const page = await show(SettingsPage, { pinia, at });
  return { ...page, server, saved: () => server.sent('PUT /api/env') };
}

/** The field whose name begins so. */
export function field(name: string) {
  const named = (of: HTMLInputElement) => of.getAttribute('aria-label') ?? of.labels?.[0]?.textContent?.trim() ?? '';
  const found = [...document.querySelectorAll('input')].find((of) => named(of).startsWith(name));
  if (!found) throw new Error(`no field ${name}`);
  return found;
}

it('shows an error and no values when the settings cannot be loaded', async () => {
  let down = true;
  await open('/settings', { 'GET /api/env': () => (down ? new Refusal(500, 'The settings file cannot be read.') : ENV) });
  expect(alerts()[0]).toContain('The settings could not be loaded. The settings file cannot be read.');
  expect(document.querySelector('input')).toBeNull();
  // The switches do not come from that file.
  expect(control('Start')).toBeTruthy();
  down = false;
  await press('Retry');
  expect(field('Parallel tasks').value).toBe('7');
});

it('saves a number by itself when the person leaves the field', async () => {
  const { saved } = await open();
  await fill(field('Parallel tasks'), '9');
  expect(saved()).toEqual([{ max_parallel_tasks: 9 }]);
  expect(document.body.textContent).toContain('Saved');
  // Leaving it again without a change sends nothing.
  await fill(field('Parallel tasks'), '9');
  expect(saved()).toHaveLength(1);
});

it('has the name of a setting and its value in a row', async () => {
  await open('/settings', { 'GET /api/env': () => ENV });
  const row = (name: string) => textsIn(field(name).closest('.row')!);
  expect(row('Parallel tasks')).toBe('Parallel tasks');
});

it('has what nearly nobody changes only where somebody has, with the way back', async () => {
  const agents = () => [...document.querySelectorAll('section[aria-label="Agents"] .row')].map(textsIn);
  let env: Partial<EnvConfig> = { ...ENV, max_checks: 4 };
  const { saved } = await open('/settings', { 'GET /api/env': () => env });
  expect(agents()).toEqual(['Parallel tasks', 'Prevent sleep', 'Parallel checks 4 Reset']);
  env = ENV;
  await press('Reset Parallel checks');
  expect(agents()).toEqual(['Parallel tasks', 'Prevent sleep']);
  expect(saved()).toEqual([{ max_checks: 0 }]);
});

it('keeps the computer awake or not, and says why it cannot', async () => {
  const { saved } = await open();
  const keeps = () => control('Prevent sleep').getAttribute('aria-checked');
  expect(keeps()).toBe('true');
  await press('Prevent sleep');
  expect(saved()).toEqual([{ keep_awake: false }]);
  expect(keeps()).toBe('false');
});

it('leaves the switch off where the computer cannot be kept awake', async () => {
  await open('/settings', {
    'GET /api/env': { ...ENV, keep_awake: false }, 'PUT /api/env': new Refusal(503, 'This computer cannot be kept awake by Wallfacer.', 'settings_awake'),
  });
  await press('Prevent sleep');
  expect(control('Prevent sleep').getAttribute('aria-checked')).toBe('false');
  expect(useToastStore().toasts.map((t) => t.message).join()).toContain('This computer cannot be kept awake by Wallfacer.');
});

it.each([
  ['Parallel tasks', '-1', 'Not saved. Enter a whole number of 1 or more.'],
  ['Parallel tasks', '0', 'Not saved. Enter a whole number of 1 or more.'],
  ['Parallel tasks', '2.7', 'Not saved. Enter a whole number of 1 or more.'],
  ['Parallel tasks', '', 'Not saved. Enter a whole number of 1 or more.'],
])('refuses %s "%s" beside the field and keeps what was typed', async (label, typed, says) => {
  const { saved } = await open();
  await fill(field(label), typed);
  expect(alerts()).toEqual([says]);
  expect(field(label).value).toBe(typed);
  expect(saved()).toEqual([]);
  // The stored number takes the message away.
  await fill(field(label), '7');
  expect(alerts()).toEqual([]);
});

it('says the range that the server names, and why another save failed', async () => {
  let answer = new Refusal(422, 'A number is outside the range of its setting.', 'settings_number_out_of_range', { field: 'max_parallel_tasks', min: 1, max: 40 });
  await open('/settings', { 'PUT /api/env': () => answer });
  await fill(field('Parallel tasks'), '50');
  expect(alerts()).toEqual(['Not saved. Enter a whole number from 1 to 40.']);
  answer = new Refusal(500, 'The disk is full.');
  await fill(field('Parallel tasks'), '30');
  expect(alerts()).toEqual(['Not saved. The disk is full.']);
  expect(field('Parallel tasks').value).toBe('30');
});

it('has no setting of a workspace without one, and names the workspace when there are several', async () => {
  const groups = () => [...document.querySelectorAll('section.group')].map((c) => textsIn(c.querySelector('header')!));
  await open();
  expect(groups()).toEqual(['Automation', 'Agents']);
  useWorkspacesStore().workspaces = ['app', 'web'].map((id) => aWorkspace(id, [`/srv/${id}`]).workspace);
  await nextTick();
  expect(groups()).toEqual(['Automation Workspace app', 'Agents']);
  openWorkspace('');
  await nextTick();
  expect(groups()).toEqual(['Agents']);
});

it('has its pages in groups at the side, each with an address of its own', async () => {
  const { router } = await open('/settings?tab=nothing');
  const list = document.querySelector<HTMLElement>('nav[aria-label="Settings"]')!;
  const current = () => list.querySelector('[aria-current="page"]')!.textContent;
  expect([...list.querySelectorAll('h2')].map(wordsOf)).toEqual(['Preferences', 'app', 'System']);
  expect([current(), document.querySelector('h1')!.textContent], 'a name that no page has opens the first').toEqual(['Execution', 'Execution']);
  await press('This computer', list);
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=computer');
  expect([current(), document.querySelector('h1')!.textContent]).toEqual(['This computer', 'This computer']);
});

it('has the agents and the workflows as one of its pages while a workspace is open. Each opens at its top, and the list is where it was after it', async () => {
  const flow = { slug: 'implement', name: 'Implement', builtin: true, steps: [{ agent_slug: 'impl', agent_name: 'Implementation' }] };
  const { router } = await open('/settings?tab=models', { 'GET /api/agents': [], 'GET /api/flows': [flow], 'GET /api/definitions/problems': [], 'GET /tasks': [] });
  expect(pagesOf('Preferences')!.slice(0, 4)).toEqual(['Execution', 'Models', 'Agents', 'Instructions']);
  await press('Agents', document.querySelector('nav[aria-label="Settings"]')!);
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents');
  const headings = () => [...document.querySelectorAll('h1')].map((h) => h.textContent);
  expect(headings()).toEqual(['Agents']);
  expect(control('New workflow').getAttribute('aria-current'), 'it is another page than this one').toBeNull();

  const reader = document.querySelector<HTMLElement>('.page-list__open')!;
  reader.scrollTo = (({ top }: { top: number }) => { reader.scrollTop = top; }) as never;
  reader.scrollTop = 300;
  await press('Implement');
  expect(router.currentRoute.value.fullPath).toBe('/settings?tab=agents&workflow=implement');
  expect(reader.scrollTop).toBe(0);
  expect(document.querySelector('nav[aria-label="Settings"] [aria-current="page"]')!.textContent).toBe('Agents');
  expect(wayBack.value).toMatchObject({ label: 'Agents', over: true });
  await router.push(wayBack.value!.to);
  await settle();
  expect([headings(), reader.scrollTop]).toEqual([['Agents'], 300]);
  await press('Implement');
  await press('Models', document.querySelector('nav[aria-label="Settings"]')!);
  expect([headings(), reader.scrollTop], 'another page begins at its top').toEqual([['Models'], 0]);

  openWorkspace('');
  await settle();
  expect(pagesOf('Preferences')).not.toContain('Agents');
});

it('has the numbers of the open workspace under its name, and asks for them again at each look', async () => {
  let spent = 2;
  const { server } = await open('/settings?tab=models', { 'GET /stats': () => ({
    total_cost_usd: spent, total_input_tokens: 1, total_output_tokens: 1, total_cache_read_tokens: 0, total_cache_creation_tokens: 0, task_count: 1,
    by_status: {}, by_activity: {}, by_workspace: {}, by_outcome: { merged: { cost_usd: spent, input_tokens: 1, output_tokens: 1, cache_read_tokens: 0, cache_creation_tokens: 0, count: 1 } }, in_vain: [], by_failure_category: {}, top_tasks: [], agent_sessions: {}, daily_usage: [],
  }) });
  const head = () => document.querySelector('header')!.textContent;
  expect(head()).toBe('Models');
  await press('Analytics');
  expect(head()).toBe('Analytics');
  expect(pagesOf('app')).toContain('Analytics');
  expect(document.body.textContent).toContain('$2.00');
  await press('Models');
  spent = 3;
  await press('Analytics');
  expect(document.body.textContent).toContain('$3.00');
  expect(server.calls.filter((c) => c.call === 'GET /stats')).toHaveLength(2);
});

it('opens the page an earlier link names, and keeps what is typed while another is looked at', async () => {
  await open('/settings?tab=sandbox');
  useConfigStore().server = settingsWith();
  await settle();
  await press('Claude');
  await fill(field('Token'), 'token-1');
  await press('Execution');
  await press('Models');
  expect(field('Token').value).toBe('token-1');
});

it('begins with the list on a phone, and keeps what is typed on a page while the list is looked at', async () => {
  windowIs(390);
  const { router } = await open('/settings');
  useConfigStore().server = settingsWith();
  const list = () => document.querySelector<HTMLElement>('nav[aria-label="Settings"]');
  expect(document.querySelector('main h1'), 'the bar has the name').toBeNull();
  await press('Models', list()!);
  expect(document.querySelector('h1')!.textContent).toBe('Models');
  expect(list()).toBeNull();
  await press('Claude');
  await fill(field('Token'), 'token-1');
  await router.push(wayBack.value!.to);
  await settle();
  expect(document.querySelector('h1')).toBeNull();
  await press('Models', list()!);
  expect(field('Token').value).toBe('token-1');
});

it.each([['github', 'GitHub'], ['linear', 'Linear'], ['calendars', 'Calendars']])('leads a link to %s to its row among the connections', async (tab, name) => {
  await open(`/settings?tab=${tab}`);
  expect(document.querySelector('h1')!.textContent).toBe('Connections');
  const rows = [...document.querySelectorAll('.open-row__name[aria-expanded]')].map((b) => [b.textContent, b.getAttribute('aria-expanded')]);
  expect(rows).toHaveLength(3);
  expect(rows.filter(([, open]) => open === 'true')).toEqual([[name, 'true']]);
});

it('changes the theme and the colors at once, in the one place that keeps them', async () => {
  await open('/settings?tab=appearance');
  const prefs = usePrefsStore();
  await press('Dark');
  expect(prefs.theme).toBe('dark');
  // Changed elsewhere, such as in the account menu.
  prefs.setTheme('auto');
  await settle();
  expect(control('System').getAttribute('aria-pressed')).toBe('true');
  const wine = field('Wine');
  wine.checked = true;
  wine.dispatchEvent(new Event('change'));
  expect(prefs.palette).toBe('wine');
  prefs.setPalette('graphite');
});

it('keeps the language that the person chooses, and loads the page again to show it', async () => {
  const again = vi.spyOn(location, 'reload').mockImplementation(() => {});
  await open('/settings?tab=appearance');
  const choice = document.querySelector('[role="group"][aria-label="Language"]')!;
  expect(textsIn(choice)).toBe('Automatic English 中文');
  expect(control('Automatic').getAttribute('aria-pressed')).toBe('true');
  await press('中文');
  expect([localStorage.getItem('wallfacer-language'), again.mock.calls.length]).toEqual(['zh', 1]);
  await press('Automatic');
  expect([localStorage.getItem('wallfacer-language'), again.mock.calls.length]).toEqual([null, 2]);
});

it('sets the key that sends a chat message', async () => {
  await open('/settings?tab=appearance');
  expect(control('Enter').getAttribute('aria-pressed')).toBe('true');
  await press('Ctrl+Enter');
  expect(control('Ctrl+Enter').getAttribute('aria-pressed')).toBe('true');
  expect(useChatPrefs().sendWith).toBe('cmd-enter');
  const rows = [...document.querySelectorAll('.row')].map(textsIn);
  expect(rows.at(-1)).toBe('Send with Enter Ctrl+Enter');
});

it('has storage, backups and the version on one page, and leads the addresses of earlier versions to each', async () => {
  const seen = vi.spyOn(Element.prototype, 'scrollIntoView');
  vi.stubGlobal('__WALLFACER__', { serverApiKey: '', version: 'v1.2.3' });
  const { router } = await open('/settings?tab=backup');
  const groups = () => [...document.querySelectorAll('.group h2')].map((h) => h.textContent);
  const shown = () => (seen.mock.instances.at(-1) as unknown as Element | undefined)?.querySelector('h2')?.textContent;
  expect(document.querySelector('h1')!.textContent).toBe('This computer');
  expect([groups(), shown()]).toEqual([['Storage', 'Backup', 'Wallfacer'], 'Backup']);
  expect(document.body.textContent).toContain('v1.2.3');
  await router.push('/settings?tab=about');
  await settle();
  expect([groups(), shown()]).toEqual([['Storage', 'Backup', 'Wallfacer'], 'Wallfacer']);
  seen.mockRestore();
});

it.each(['execution', 'models', 'appearance', 'notifications', 'recording', 'connections', 'devices', 'computer'])('does not repeat the name of the page %s on a group', async (tab) => {
  await open(`/settings?tab=${tab}`);
  const groups = [...document.querySelectorAll('main .group h2')].map((h) => h.textContent!.trim());
  expect(groups).not.toContain(document.querySelector('h1')!.textContent);
});

it('plays the logo each time it is pressed', async () => {
  await open('/settings?tab=about');
  const logo = control('Play logo animation');
  for (let time = 0; time < 2; time++) {
    await press('Play logo animation');
    expect(logo.className).toContain('mark--rolls');
    logo.querySelector('circle')!.dispatchEvent(new Event('animationend', { bubbles: true }));
    await nextTick();
    expect(logo.className).not.toContain('mark--rolls');
  }
});

it('saves with the Enter key', async () => {
  const { saved } = await open();
  const input = field('Parallel tasks');
  input.value = '4';
  input.dispatchEvent(new Event('input', { bubbles: true }));
  await key(input, 'Enter');
  expect(saved()).toEqual([{ max_parallel_tasks: 4 }]);
});

describe('notifications', () => {
  afterEach(() => { vi.unstubAllGlobals(); vi.restoreAllMocks(); });

  /** What stands in the row of a place to which notifications go. */
  function place(name: string) {
    const row = [...document.querySelectorAll('.row')].find((r) => r.querySelector('.row-title')?.textContent === name);
    if (!row) throw new Error(`no row ${name}`);
    return textsIn(row);
  }

  /** A browser that answers the question whether notifications may be shown. */
  function browser(answer: NotificationPermission) {
    const asks = vi.fn(async () => { stub.permission = answer; return answer; });
    const stub = { permission: 'default' as NotificationPermission, requestPermission: asks };
    vi.stubGlobal('Notification', stub);
    return asks;
  }

  it('asks the browser when the person first wants to be told of something', async () => {
    const asks = browser('granted');
    const { saved } = await open('/settings?tab=notifications');
    expect(place('Browser')).toBe('Browser Not allowed Allow…');
    await press('Tasks waiting for you');
    expect(saved()).toEqual([{ notify_waiting: true }]);
    expect(control('Tasks waiting for you').getAttribute('aria-checked')).toBe('true');
    expect(control('Failing checks on GitHub').getAttribute('aria-checked')).toBe('false');
    expect(asks).toHaveBeenCalledOnce();
    expect(place('Browser')).toBe('Browser Allowed');
    await press('Tasks waiting for you');
    expect(saved().at(-1)).toEqual({ notify_waiting: false });
  });

  it('tells the person of their day at the time and on the days that they choose', async () => {
    const asks = browser('granted');
    const { saved } = await open('/settings?tab=notifications');
    await press('Daily summary');
    expect(asks).toHaveBeenCalledOnce();
    const time = () => document.querySelector<HTMLInputElement>('[aria-label="Time"]');
    expect(time()!.value).toBe('08:30');
    await fill(time()!, '07:15');
    await press('Friday');
    await press('Daily summary');
    expect(time()).toBeNull();
    await press('Daily summary');
    const [days, four] = [[1, 2, 3, 4, 5], [1, 2, 3, 4]];
    expect(saved()).toEqual([{ at: '08:30', days }, { at: '07:15', days }, { at: '07:15', days: four }, { at: '' }, { at: '07:15', days: four }].map((notify_day) => ({ notify_day })));
    await fill(time()!, '');
    expect(saved()).toHaveLength(5);
  });

  it('says where a browser that refuses can be changed, and saves the choice all the same', async () => {
    const asks = browser('denied');
    const { saved } = await open('/settings?tab=notifications');
    await press('Allow…');
    expect(place('Browser')).toBe('Browser Click the icon beside the address to allow notifications Blocked');
    await press('Failing checks on GitHub');
    expect(saved()).toEqual([{ notify_failing: true }]);
    expect(asks).toHaveBeenCalledOnce();
  });

  it('names Safari’s own settings there, which has no icon for it', async () => {
    vi.spyOn(navigator, 'userAgent', 'get').mockReturnValue('Mozilla/5.0 (Macintosh) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15');
    browser('denied');
    await open('/settings?tab=notifications');
    await press('Allow…');
    expect(place('Browser')).toContain('Safari › Settings › Websites › Notifications');
  });

  it('has this computer only where it shows notifications by itself', async () => {
    await open('/settings?tab=notifications');
    expect(document.body.textContent).toContain('Notify');
    expect(() => place('Computer')).toThrow();
    await open('/settings?tab=notifications', { 'GET /api/env': { ...ENV, shows_notices: true } });
    expect(place('Computer')).toBe('Computer On');
  });
});
