// The Changes tab caches its diff with a diffFetched flag. When the user
// switches tasks while the tab stays open (the TaskDetail instance is reused,
// with no :key), the per-task watcher must reset that flag and refetch, or the
// diff stays pinned to the previous task.

import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { createApp, defineComponent, h, ref } from 'vue';
import { createRouter, createMemoryHistory } from 'vue-router';
import { createPinia, setActivePinia, type Pinia } from 'pinia';
import TaskDetail from './TaskDetail.vue';
import type { Task } from '../api/types';
import { aTask } from '../../tests/task';

const makeTask = (id: string, over: Partial<Task> = {}) => aTask({ id, title: `Task ${id}`, status: 'done', ...over });

let activePinia: Pinia;
let originalFetch: typeof globalThis.fetch;
let diffCalls: string[] = [];

beforeEach(() => {
  activePinia = createPinia();
  setActivePinia(activePinia);
  originalFetch = globalThis.fetch;
  globalThis.fetch = vi.fn(async (input: RequestInfo | URL): Promise<Response> => {
    const url = typeof input === 'string' ? input : input.toString();
    if (url.includes('/diff')) {
      diffCalls.push(url);
      return new Response(JSON.stringify({ diff: '', behind_counts: {} }), { status: 200 });
    }
    return new Response('[]', { status: 200 });
  }) as unknown as typeof globalThis.fetch;
});

afterEach(() => {
  globalThis.fetch = originalFetch;
  diffCalls = [];
});

async function settle() {
  for (let i = 0; i < 8; i++) await new Promise((r) => setTimeout(r, 0));
}

describe('TaskDetail Changes tab', () => {
  it('refetches the diff when the task changes while the tab stays open', async () => {
    const task = ref(makeTask('task-aaa'));
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ path: '/', component: { template: '<div />' } }],
    });
    await router.push('/');
    await router.isReady();

    const host = document.createElement('div');
    document.body.appendChild(host);
    const Wrapper = defineComponent({
      setup() {
        return () => h(TaskDetail, { task: task.value, initialTab: 'changes' });
      },
    });
    const app = createApp(Wrapper);
    app.use(activePinia);
    app.use(router);
    app.mount(host);

    await settle();
    expect(diffCalls.filter((u) => u.includes('task-aaa'))).toHaveLength(1);

    task.value = makeTask('task-aaa', { updated_at: '2026-09-13T12:00:00Z' });
    await settle();
    expect(diffCalls.filter((u) => u.includes('task-aaa'))).toHaveLength(2);

    // Switch to a different task while the Changes tab is open.
    task.value = makeTask('task-bbb');
    await settle();

    expect(diffCalls.filter((u) => u.includes('task-bbb'))).toHaveLength(1);

    app.unmount();
  });
});
