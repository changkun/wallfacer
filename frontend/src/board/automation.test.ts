import { beforeEach, describe, expect, it } from 'vitest';
import type { WorkspaceState } from '../api/types';
import type { AutomationSwitches } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useToastStore } from '../ui/toast';
import { control, openWorkspace, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import AutomationMenu from './AutomationMenu.vue';

const on = (...which: (keyof AutomationSwitches)[]) => {
  const automation = { autoimplement: false, autotest: false, review: false, autosubmit: false, repair: false, errors: false };
  for (const id of which) automation[id] = true;
  return { automation };
};
/** What the server answers to a change: the switches, and nothing else of the workspace. */
const nowOn = (...which: (keyof AutomationSwitches)[]) => on(...which).automation;
const LOCAL = ['Start tasks', 'Test each result', 'Review each result', 'Merge finished work'];
const switches = () => [...document.querySelectorAll('[role=switch]')].map((s) => s.getAttribute('aria-label'));

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/srv/app'], on('autotest'));
});

describe('the automation', () => {
  it('shows on its button whether anything is on', async () => {
    await show(AutomationMenu, { pinia });
    expect(control('Automation: on')).toBeTruthy();
    openWorkspace('two');
    await settle();
    expect(control('Automation: off')).toBeTruthy();
  });

  it('changes one switch of the workspace', async () => {
    const server = serve({ 'PUT /automation': nowOn('autotest', 'autosubmit') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Merge finished work');
    expect(server.calls.map((c) => [c.call, c.body])).toEqual([['PUT /automation', { autosubmit: true }]]);
    expect(control('Merge finished work').getAttribute('aria-checked')).toBe('true');
    expect(useOpenWorkspaceStore().folders).toEqual(['/srv/app']);
  });

  it('keeps what the stream says while a switch is saved', async () => {
    const at = useOpenWorkspaceStore();
    serve({
      // The server has switched Test off meanwhile, and says so before the answer is here.
      'PUT /automation': () => {
        at.tell({ ...at.state!, ...on('autosubmit') });
        return nowOn('autotest', 'autosubmit');
      },
    });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Merge finished work');
    expect(control('Merge finished work').getAttribute('aria-checked')).toBe('true');
    expect(control('Test each result').getAttribute('aria-checked')).toBe('false');
  });

  it('says which step has stopped by an error, until it goes on', async () => {
    const rests = (name: string) => ({ name, healthy: false, failures: 2, retry_at: '2026-06-01T10:00:00Z', last_reason: 'disk full' });
    const now = (...watcher_health: WorkspaceState['watcher_health'] & object) => {
      openWorkspace('one', ['/srv/app'], { ...on('autotest', 'autosubmit'), watcher_health });
      return settle();
    };
    await show(AutomationMenu, { pinia });
    await now({ name: 'auto-test', healthy: true }, rests('auto-submit'), rests('auto-review'));
    await press('Automation: stopped by an error');
    const steps = () => [...document.querySelectorAll('.automation-switches li')].map((li) => li.textContent).filter((t) => t!.includes('Stopped'));
    expect(steps()).toEqual([expect.stringMatching(/^Merge finished work\s*Stopped by an error\. Retrying soon\./)]);
    const why = document.querySelector('details')!;
    expect(why.open).toBe(false);
    why.querySelector('summary')!.click();
    expect(why.open).toBe(true);
    expect(why.textContent).toMatch(/disk full$/);
    // One that is off does nothing, so it has not stopped either.
    await now(rests('auto-review'));
    expect(steps()).toEqual([]);
    expect(control('Automation: on')).toBeTruthy();
  });

  it('has a switch for each step, in the order in which they follow each other', async () => {
    const server = serve({ 'PUT /automation': nowOn('review') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual(LOCAL);
    expect([...document.querySelectorAll('.automation-switches li')].map((li) => li.textContent!.trim()), 'a name and its switch, nothing else').toEqual(LOCAL);
    await press('Review each result');
    expect(server.sent('PUT /automation')).toEqual([{ review: true }]);
    expect(control('Review each result').getAttribute('aria-checked')).toBe('true');
  });

  it('has no switch for what is not possible here', async () => {
    openWorkspace('one', ['/srv/app'], { automation_rows: ['autoimplement', 'autotest', 'autosubmit'] });
    await show(AutomationMenu, { pinia });
    await press('Automation: off');
    expect(switches()).toEqual(LOCAL.filter((name) => name !== 'Review each result'));
  });

  it('has one switch for what GitHub says of the work', async () => {
    openWorkspace('one', ['/srv/app'], { ...on('repair'), automation_rows: ['autoimplement', 'autotest', 'autosubmit', 'review', 'repair'] });
    const server = serve({ 'PUT /automation': nowOn() });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual([...LOCAL, 'Fix failed checks']);
    expect(control('Fix failed checks').getAttribute('aria-checked')).toBe('true');
    await press('Fix failed checks');
    expect(server.sent('PUT /automation')).toEqual([{ repair: false }]);
    expect(control('Fix failed checks').getAttribute('aria-checked')).toBe('false');
  });

  it('begins with the errors in production, where there is a source of them', async () => {
    openWorkspace('one', ['/srv/app'], { ...on(), automation_rows: ['autoimplement', 'autosubmit', 'errors'] });
    const server = serve({ 'PUT /automation': nowOn('errors') });
    await show(AutomationMenu, { pinia });
    await press('Automation: off');
    expect(switches()).toEqual(['Create tasks from errors', 'Start tasks', 'Merge finished work']);
    await press('Create tasks from errors');
    expect(server.sent('PUT /automation')).toEqual([{ errors: true }]);
    expect(control('Create tasks from errors').getAttribute('aria-checked')).toBe('true');
  });

  it('leaves the switch as it was when the server refuses, and says so', async () => {
    serve({ 'PUT /automation': new Refusal(500, 'The disk is full.') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Merge finished work');
    expect(control('Merge finished work').getAttribute('aria-checked')).toBe('false');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual([expect.stringContaining('The disk is full.')]);
  });
});
