import { beforeEach, describe, expect, it } from 'vitest';
import type { ServerConfig, WorkspaceState } from '../api/types';
import type { AutomationSwitches } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useToastStore } from '../ui/toast';
import { control, openWorkspace, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import AutomationMenu from './AutomationMenu.vue';

const on = (...which: (keyof AutomationSwitches)[]) => {
  const automation = { autoimplement: false, autosubmit: false, autosync: false, repair: false, revise: false };
  for (const id of which) automation[id] = true;
  return { automation };
};
/** What the server answers to a change: the switches, and nothing else of the workspace. */
const nowOn = (...which: (keyof AutomationSwitches)[]) => on(...which).automation;
const LOCAL = ['Start tasks from the backlog', 'Merge finished work', 'Sync waiting tasks with the base branch'];
const switches = () => [...document.querySelectorAll('[role=switch]')].map((s) => s.getAttribute('aria-label'));

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/srv/app'], on('autosync'));
  useConfigStore().server = {} as ServerConfig;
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
    const server = serve({ 'PUT /automation': nowOn('autosync', 'autosubmit') });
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
      // The server has switched the sync off meanwhile, and says so before the answer is here.
      'PUT /automation': () => {
        at.tell({ ...at.state!, ...on('autosubmit') });
        return nowOn('autosync', 'autosubmit');
      },
    });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Merge finished work');
    expect(control('Merge finished work').getAttribute('aria-checked')).toBe('true');
    expect(control('Sync waiting tasks with the base branch').getAttribute('aria-checked')).toBe('false');
  });

  it('says which step has stopped by an error, until it goes on', async () => {
    const rests = (name: string) => ({ name, healthy: false, failures: 2, retry_at: '2026-06-01T10:00:00Z', last_reason: 'disk full' });
    const now = (...watcher_health: WorkspaceState['watcher_health'] & object) => {
      openWorkspace('one', ['/srv/app'], { ...on('repair', 'autosubmit'), watcher_health });
      return settle();
    };
    await show(AutomationMenu, { pinia });
    await now({ name: 'host', healthy: true }, rests('auto-submit'), rests('auto-sync'));
    await press('Automation: stopped by an error');
    const steps = () => [...document.querySelectorAll('.automation-switches li')].map((li) => li.textContent).filter((t) => t!.includes('Stopped'));
    expect(steps()).toEqual([expect.stringMatching(/^Merge finished work\s*Stopped by an error\. Retrying soon\./)]);
    const why = document.querySelector('details')!;
    expect(why.open).toBe(false);
    why.querySelector('summary')!.click();
    expect(why.open).toBe(true);
    expect(why.textContent).toMatch(/disk full$/);
    // One that is off does nothing, so it has not stopped either.
    await now(rests('auto-sync'));
    expect(steps()).toEqual([]);
    expect(control('Automation: on')).toBeTruthy();
  });

  it('has a switch for each step, in the order in which they follow each other', async () => {
    const server = serve({ 'PUT /automation': nowOn('autoimplement') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual(LOCAL);
    expect([...document.querySelectorAll('.automation-switches li')].map((li) => li.textContent!.trim()), 'a name and its switch, nothing else').toEqual(LOCAL);
    await press('Start tasks from the backlog');
    expect(server.sent('PUT /automation')).toEqual([{ autoimplement: true }]);
    expect(control('Start tasks from the backlog').getAttribute('aria-checked')).toBe('true');
  });

  it('has a switch for the checks and one for the reviews of a repository on GitHub', async () => {
    openWorkspace('one', ['/srv/app'], { ...on('repair'), github: ['https://github.com/acme/app'] });
    const server = serve({ 'PUT /automation': nowOn('repair', 'revise') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual([...LOCAL, 'Send failed GitHub checks to the agent', 'Send GitHub reviews to the agent']);
    expect(control('Send failed GitHub checks to the agent').getAttribute('aria-checked')).toBe('true');
    await press('Send GitHub reviews to the agent');
    expect(server.sent('PUT /automation')).toEqual([{ revise: true }]);
    expect(control('Send GitHub reviews to the agent').getAttribute('aria-checked')).toBe('true');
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
