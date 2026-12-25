import { beforeEach, describe, expect, it } from 'vitest';
import type { ServerConfig } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useToastStore } from '../ui/toast';
import { Refusal, control, press, serve, show, stores } from '../../tests/page';
import AutomationMenu from './AutomationMenu.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => {
  pinia = stores();
  useConfigStore().server = { workspace_id: 'one', autotest: true } as ServerConfig;
});

describe('the automation', () => {
  it('shows on its button whether anything is on', async () => {
    await show(AutomationMenu, { pinia });
    expect(control('Automation: on')).toBeTruthy();
    useConfigStore().server = { workspace_id: 'one' } as ServerConfig;
    await Promise.resolve();
    expect(control('Automation: off')).toBeTruthy();
  });

  it('changes one switch', async () => {
    const server = serve({ 'PUT /api/config': {}, 'GET /api/config': { workspace_id: 'one', autotest: true, autosubmit: true } });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    await press('Submit');
    expect(server.sent('PUT /api/config')).toEqual([{ autosubmit: true }]);
    expect(control('Submit').getAttribute('aria-checked')).toBe('true');
  });

  it('has a switch for each step, in the order in which they follow each other', async () => {
    const server = serve({ 'PUT /api/config': {}, 'GET /api/config': { workspace_id: 'one', review: true } });
    await show(AutomationMenu, { pinia });
    await press('Automation: on');
    expect([...document.querySelectorAll('[role=switch]')].map((s) => s.getAttribute('aria-label'))).toEqual(['Implement', 'Test', 'Review', 'Submit', 'Catch up', 'Push']);
    await press('Review');
    expect(server.sent('PUT /api/config')).toEqual([{ review: true }]);
    expect(control('Review').getAttribute('aria-checked')).toBe('true');
  });

  it('has no switch for a review on a computer that cannot run one', async () => {
    useConfigStore().server = { workspace_id: 'one', review_supported: false } as ServerConfig;
    await show(AutomationMenu, { pinia });
    await press('Automation: off');
    expect([...document.querySelectorAll('[role=switch]')].map((s) => s.getAttribute('aria-label'))).toEqual(['Implement', 'Test', 'Submit', 'Catch up', 'Push']);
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
