import { beforeEach, describe, expect, it } from 'vitest';
import type { ServerConfig } from '../api/types';
import type { AutomationSwitches } from '../api/types.gen';
import { useConfigStore } from '../stores/config';
import { useToastStore } from '../ui/toast';
import { aWorkspace, control, openWorkspace, press, Refusal, serve, settle, show, stores } from '../../tests/page';
import AutomationMenu from './AutomationMenu.vue';

const on = (...which: (keyof AutomationSwitches)[]) => {
  const automation = { autoimplement: false, autotest: false, review: false, autosubmit: false, autosync: false, repair: false, revise: false };
  for (const id of which) automation[id] = true;
  return { automation };
};
const switches = () => [...document.querySelectorAll('[role=switch]')].map((s) => s.getAttribute('aria-label'));

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  openWorkspace('one', ['/srv/app'], on('autotest'));
  useConfigStore().server = { autopush: false } as ServerConfig;
});

describe('the automation', () => {
  it('shows on its button whether anything is on', async () => {
    await show(AutomationMenu, { pinia });
    expect(control('Automation: on')).toBeTruthy();
    openWorkspace('two');
    await settle();
    expect(control('Automation: off')).toBeTruthy();
    useConfigStore().server = { autopush: true } as ServerConfig;
    await settle();
    expect(control('Automation: on')).toBeTruthy();
  });

  it('changes one switch of the workspace', async () => {
    const server = serve({ 'PUT /automation': aWorkspace('one', ['/srv/app'], on('autotest', 'autosubmit')) });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Submit');
    expect(server.calls.map((c) => [c.call, c.body])).toEqual([['PUT /automation', { autosubmit: true }]]);
    expect(control('Submit').getAttribute('aria-checked')).toBe('true');
  });

  it('changes the push for all workspaces', async () => {
    const server = serve({ 'PUT /api/config': {}, 'GET /api/config': { autopush: true } });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Push');
    expect(server.sent('PUT /api/config')).toEqual([{ autopush: true }]);
    expect(control('Push').getAttribute('aria-checked')).toBe('true');
  });

  it('has a switch for each step, in the order in which they follow each other', async () => {
    const server = serve({ 'PUT /automation': aWorkspace('one', ['/srv/app'], on('review')) });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual(['Implement', 'Test', 'Review', 'Submit', 'Catch up', 'Push']);
    await press('Review');
    expect(server.sent('PUT /automation')).toEqual([{ review: true }]);
    expect(control('Review').getAttribute('aria-checked')).toBe('true');
  });

  it('has no switch for a review on a computer that cannot run one', async () => {
    useConfigStore().server = { review_supported: false } as ServerConfig;
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual(['Implement', 'Test', 'Submit', 'Catch up', 'Push']);
  });

  it('has a switch for the checks and one for the reviews of a repository on GitHub', async () => {
    openWorkspace('one', ['/srv/app'], { ...on('repair'), on_github: true });
    const server = serve({ 'PUT /automation': aWorkspace('one', ['/srv/app'], { ...on('repair', 'revise'), on_github: true }) });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect(switches()).toEqual(['Implement', 'Test', 'Review', 'Submit', 'Catch up', 'Repair', 'Revise', 'Push']);
    expect(control('Repair').getAttribute('aria-checked')).toBe('true');
    await press('Revise');
    expect(server.sent('PUT /automation')).toEqual([{ revise: true }]);
    expect(control('Revise').getAttribute('aria-checked')).toBe('true');
  });

  it('leaves the switch as it was when the server refuses, and says so', async () => {
    serve({ 'PUT /api/config': new Refusal(422, 'Automatic push is off for this server.') });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Push');
    expect(control('Push').getAttribute('aria-checked')).toBe('false');
    expect(useToastStore().toasts.map((t) => t.message)).toEqual([expect.stringContaining('Automatic push is off for this server.')]);
  });
});
