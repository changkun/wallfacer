// The Overview-tab feedback submit must POST the text under the `message` key,
// the key the SubmitFeedback handler decodes (json:"message"). It previously sent
// `feedback`, leaving message empty so the handler 400'd ("message is required").

import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { createApp, defineComponent, h } from 'vue';
import { createRouter, createMemoryHistory } from 'vue-router';
import { createPinia, setActivePinia, type Pinia } from 'pinia';
import TaskDetail from './TaskDetail.vue';
import type { Task } from '../api/types';
import { aTask } from '../../tests/task';

const makeTask = (id: string, over: Partial<Task> = {}) => aTask({ id, title: `Task ${id}`, status: 'waiting', ...over });

let activePinia: Pinia;
let originalFetch: typeof globalThis.fetch;
let feedbackBodies: unknown[] = [];

beforeEach(() => {
  activePinia = createPinia();
  setActivePinia(activePinia);
  originalFetch = globalThis.fetch;
  globalThis.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const url = typeof input === 'string' ? input : input.toString();
    if (url.includes('/feedback')) {
      feedbackBodies.push(init?.body ? JSON.parse(String(init.body)) : null);
      return new Response(JSON.stringify({ status: 'resumed' }), { status: 200 });
    }
    if (url.includes('/diff')) {
      return new Response(JSON.stringify({ diff: '', behind_counts: {} }), { status: 200 });
    }
    return new Response('[]', { status: 200 });
  }) as unknown as typeof globalThis.fetch;
});

afterEach(() => {
  globalThis.fetch = originalFetch;
  feedbackBodies = [];
});

async function settle() {
  for (let i = 0; i < 8; i++) await new Promise((r) => setTimeout(r, 0));
}

describe('TaskDetail feedback submit', () => {
  it.each(['spec', 'activity', 'changes', 'verification', 'events', 'timeline'])('keeps the latest reply and feedback reachable from %s', async (initialTab) => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/', component: { template: '<div />' } }],
    });
    await router.push('/');
    await router.isReady();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const app = createApp(defineComponent({
      setup() {
        return () => h(TaskDetail, { task: makeTask('task-fb', { prompt: 'Long task instructions. '.repeat(1000), result: 'Please confirm the new layout.' }), initialTab });
      },
    }));
    app.use(activePinia);
    app.use(router);
    app.mount(host);
    await settle();

    const textarea = host.querySelector('textarea');
    expect(textarea).toBeTruthy();
    expect(textarea!.closest('[data-main-tab-section]')).toBeNull();
    const response = host.querySelector('.sheet-main')!.firstElementChild!;
    expect(response.textContent).toContain('Please confirm the new layout.');
    expect(response.contains(textarea)).toBe(true);
    (textarea as HTMLTextAreaElement).value = 'please fix the race';
    textarea!.dispatchEvent(new Event('input'));
    await settle();

    // Find the Submit Feedback button and click it.
    const btn = Array.from(host.querySelectorAll('button')).find(
      (b) => /submit feedback/i.test(b.textContent || ''),
    );
    expect(btn).toBeTruthy();
    btn!.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    await settle();

    expect(feedbackBodies).toHaveLength(1);
    expect(feedbackBodies[0]).toEqual({ message: 'please fix the race' });

    app.unmount();
  });
});
