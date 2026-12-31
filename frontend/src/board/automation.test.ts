import { beforeEach, describe, expect, it } from 'vitest';
import type { WorkspaceState } from '../api/types';
import type { AutomationSwitches } from '../api/types.gen';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useToastStore } from '../ui/toast';
import { control, openWorkspace, press, Refusal, serve, settle, show, stores, switched, textsIn, wordsOf } from '../../tests/page';
import AutomationMenu from './AutomationMenu.vue';

const on = (...which: (keyof AutomationSwitches)[]) => ({ automation: switched(...which) });
const LOCAL = ['Start', 'Merge'];
const switches = () => [...document.querySelectorAll('[role=switch]')].map((s) => s.textContent!.trim());

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/srv/app'], on('autoimplement'));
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
    const server = serve({ 'PUT /automation': switched('autoimplement', 'autosubmit') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Merge');
    expect(server.calls.map((c) => [c.call, c.body])).toEqual([['PUT /automation', { autosubmit: true }]]);
    expect(control('Merge').getAttribute('aria-checked')).toBe('true');
    expect(useOpenWorkspaceStore().folders).toEqual(['/srv/app']);
  });

  it('keeps what the stream says while a switch is saved', async () => {
    const at = useOpenWorkspaceStore();
    serve({
      // The server has switched the start of tasks off meanwhile, and says so before the answer is here.
      'PUT /automation': () => {
        at.tell({ ...at.state!, ...on('autosubmit') });
        return switched('autoimplement', 'autosubmit');
      },
    });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Merge');
    expect(control('Merge').getAttribute('aria-checked')).toBe('true');
    expect(control('Start').getAttribute('aria-checked')).toBe('false');
  });

  it('says which step has stopped by an error, until it goes on', async () => {
    const rests = (name: string) => ({ name, healthy: false, failures: 2, retry_at: '2026-06-01T10:00:00Z', last_reason: 'disk full' });
    const now = (...watcher_health: WorkspaceState['watcher_health'] & object) => {
      openWorkspace('one', ['/srv/app'], { ...on('repair', 'autosubmit'), watcher_health });
      return settle();
    };
    await show(AutomationMenu, { pinia });
    await now({ name: 'host', healthy: true }, rests('auto-submit'), rests('auto-promote'));
    await press('Automation: stopped by an error');
    const steps = () => [...document.querySelectorAll('.automation-switches li')].map((li) => li.textContent).filter((t) => t!.includes('Stopped'));
    expect(steps()).toEqual([expect.stringMatching(/^Merge\s*Stopped by an error\. Retrying soon\./)]);
    const why = document.querySelector('details')!;
    expect(why.open).toBe(false);
    why.querySelector('summary')!.click();
    expect(why.open).toBe(true);
    expect(why.textContent).toMatch(/disk full$/);
    // One that is off does nothing, so it has not stopped either.
    await now(rests('auto-promote'));
    expect(steps()).toEqual([]);
    expect(control('Automation: on')).toBeTruthy();
  });

  it('has a switch for each step, in the order in which they follow each other', async () => {
    const server = serve({ 'PUT /automation': switched('autoimplement', 'autosubmit') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual(LOCAL);
    expect([...document.querySelectorAll('.automation-switches li')].map((li) => li.textContent!.trim()), 'a name and its switch, nothing else').toEqual(LOCAL);
    await press('Merge');
    expect(server.sent('PUT /automation')).toEqual([{ autosubmit: true }]);
    expect(control('Merge').getAttribute('aria-checked')).toBe('true');
  });

  it('has no switch for what is not possible here', async () => {
    openWorkspace('one', ['/srv/app'], { automation_rows: ['autosubmit'] });
    await show(AutomationMenu, { pinia });
    await press('Automation: off');
    expect(switches()).toEqual(['Merge']);
  });

  it('has one switch for what GitHub says of the work', async () => {
    openWorkspace('one', ['/srv/app'], { ...on('repair'), automation_rows: ['autoimplement', 'autosubmit', 'repair'] });
    const server = serve({ 'PUT /automation': switched() });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual(['Start', 'Fix', 'Merge']);
    expect(control('Fix').getAttribute('aria-checked')).toBe('true');
    await press('Fix');
    expect(server.sent('PUT /automation')).toEqual([{ repair: false }]);
    expect(control('Fix').getAttribute('aria-checked')).toBe('false');
  });

  it('has a switch for each decision that a person can hand over, in the order of the work', async () => {
    const { release, ...others } = switched('autoimplement', 'repair', 'autosubmit');
    openWorkspace('one', ['/srv/app'], { automation_rows: ['release', ...Object.keys(others)] });
    await show(AutomationMenu, { pinia });
    await press('Automation: off');
    expect([...document.querySelectorAll('.automation-switches__one')].map((row) => row.querySelector('.app-switch__label, .automation-switches__name')?.textContent?.trim())).toEqual(['Start', 'Fix', 'Merge', 'Release']);
    expect(release).toBe('off');
  });

  it('ends with how often releases are made, where there is one to follow', async () => {
    openWorkspace('one', ['/srv/app'], { automation_rows: ['autoimplement', 'autosubmit', 'release'] });
    const server = serve({ 'PUT /automation': { ...switched(), release: 'day' } });
    await show(AutomationMenu, { pinia });
    await press('Automation: off');
    expect([...document.querySelectorAll('.automation-switches li')].map(textsIn)).toEqual(['Start', 'Merge', 'Release Off']);
    document.querySelector<HTMLElement>('.automation-switches label')!.click();
    await settle();
    expect([...document.querySelectorAll('[role="option"]')].map(wordsOf)).toEqual(['Off', 'Merge', 'Daily', 'Weekly']);
    await press('Daily');
    expect(server.sent('PUT /automation')).toEqual([{ release: 'day' }]);
    expect(wordsOf(control('Release'))).toBe('Daily');
    expect(control('Automation: on')).toBeTruthy();
  });

  it('leaves the switch as it was when the server refuses, and says so', async () => {
    serve({ 'PUT /automation': new Refusal(500, 'The disk is full.') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Merge');
    expect(control('Merge').getAttribute('aria-checked')).toBe('false');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual([expect.stringContaining('The disk is full.')]);
  });
});
