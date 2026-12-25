// The Verification tab shows only the test/verify-phase transcript — turns at
// or after task.test_run_start_turn. Implementation turns live in Activity and
// the latest result in Spec, so they are not repeated here.

import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { createApp, type App } from 'vue';
import { createRouter, createMemoryHistory, type Router } from 'vue-router';
import { createPinia, setActivePinia, type Pinia } from 'pinia';
import TaskDetail from './TaskDetail.vue';
import type { Task } from '../api/types';
import { aTask } from '../../tests/task';

const makeTask = (id: string, over: Partial<Task> = {}) => aTask({ id, title: `Task ${id}`, status: 'done', ...over });

// Build an /events?type=output payload from a list of result strings.
function outputEvents(results: string[]) {
  return results.map((result, i) => ({
    id: `ev-${i}`,
    event_type: 'output',
    created_at: '',
    data: { result },
  }));
}

let activePinia: Pinia;
let originalFetch: typeof globalThis.fetch;
let outputs: string[] = [];

beforeEach(() => {
  activePinia = createPinia();
  setActivePinia(activePinia);
  originalFetch = globalThis.fetch;
  globalThis.fetch = vi.fn(async (input: RequestInfo | URL): Promise<Response> => {
    const url = typeof input === 'string' ? input : input.toString();
    if (url.includes('type=output')) {
      return new Response(JSON.stringify(outputEvents(outputs)), { status: 200 });
    }
    return new Response('[]', { status: 200 });
  }) as unknown as typeof globalThis.fetch;
});

afterEach(() => {
  globalThis.fetch = originalFetch;
  outputs = [];
});

interface Mounted { app: App; host: HTMLElement; router: Router }

async function mountVerification(results: string[], overrides: Partial<Task> = {}): Promise<Mounted> {
  outputs = results;
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/', component: { template: '<div />' } }],
  });
  await router.push('/');
  await router.isReady();

  const host = document.createElement('div');
  document.body.appendChild(host);
  const app = createApp(TaskDetail, { task: makeTask('t1', overrides), initialTab: 'verification' });
  app.use(activePinia);
  app.use(router);
  app.mount(host);

  // Let onMounted -> fetchResults (async fetch) settle.
  for (let i = 0; i < 6; i++) await new Promise((r) => setTimeout(r, 0));
  return { app, host, router };
}

describe('TaskDetail Verification tab', () => {
  it('shows the test-phase transcript with turn labels', async () => {
    // test_run_start_turn=1 → every output belongs to the verification phase.
    const { app, host } = await mountVerification(
      ['VERIFY_TURN_ONE first.', 'VERIFY_TURN_TWO second.'],
      { test_run_start_turn: 1 } as Partial<Task>,
    );

    const section = host.querySelector('[data-main-tab-section="verification"]')!;
    expect(section.textContent).toContain('VERIFY_TURN_ONE');
    expect(section.textContent).toContain('VERIFY_TURN_TWO');
    expect(section.textContent).toContain('Turn 1');
    expect(section.textContent).toContain('Turn 2');
    expect(section.querySelectorAll('.result-entry').length).toBe(2);

    app.unmount();
  });

  it('shows an empty state when there is no verification run (impl-only turns are not repeated)', async () => {
    // No test_run_start_turn → the outputs are implementation turns, shown in
    // Activity/Spec instead, so Verification is empty.
    const { app, host } = await mountVerification(['implementation answer only.']);

    const section = host.querySelector('[data-main-tab-section="verification"]')!;
    expect(section.textContent).toContain('No adversarial verification has run');
    expect(section.querySelector('.result-entry')).toBeNull();

    app.unmount();
  });
});
