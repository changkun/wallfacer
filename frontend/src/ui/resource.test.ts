import { afterEach, describe, expect, it, vi } from 'vitest';
import { createApp, effectScope, h, nextTick, ref } from 'vue';
import { useResource } from './resource';
import LoadState from './LoadState.vue';

const scopes: ReturnType<typeof effectScope>[] = [];
function scoped<T>(f: () => T): T {
  const s = effectScope();
  scopes.push(s);
  return s.run(f)!;
}
afterEach(() => { scopes.splice(0).forEach((s) => s.stop()); document.body.innerHTML = ''; });

describe('useResource', () => {
  it('keeps what it had when a reload fails', async () => {
    const load = vi.fn().mockResolvedValueOnce(['a']).mockRejectedValueOnce(new Error('It broke.')).mockResolvedValueOnce(['b']);
    const r = scoped(() => useResource<string[]>(load));
    expect(r.loading.value).toBe(true);
    await vi.waitFor(() => expect(r.data.value).toEqual(['a']));
    await r.reload();
    expect([r.data.value, r.error.value, r.loading.value]).toEqual([['a'], 'It broke.', false]);
    await r.reload();
    expect([r.data.value, r.error.value]).toEqual([['b'], '']);
  });

  it('drops an answer that a later load has overtaken', async () => {
    const answers: ((v: string) => void)[] = [];
    const id = ref(1);
    const r = scoped(() => useResource<string>(() => new Promise((done) => answers.push(done)), { forgetOn: [id] }));
    id.value = 2;
    await nextTick();
    answers[1]('second');
    await nextTick();
    answers[0]('first');
    await vi.waitFor(() => expect(r.data.value).toBe('second'));
    id.value = 3;
    await nextTick();
    expect(r.data.value).toBeUndefined(); // it belonged to 2
  });
});

describe('LoadState', () => {
  const empty = (list: string[]) => list.length === 0;
  async function draw(load: () => Promise<string[]>) {
    const app = createApp({
      setup() {
        const of = useResource(load);
        return () => h(LoadState as never, { of, failed: 'The routines could not be loaded.', isEmpty: empty }, {
          default: ({ value }: { value: string[] }) => value.join(),
          empty: () => 'No routines yet.',
        });
      },
    });
    app.mount(document.body.appendChild(document.createElement('div')));
    await nextTick();
  }
  const text = () => document.body.textContent ?? '';

  it('tells loading, failure, nothing and content apart', async () => {
    let fail: (e: Error) => void;
    let answer: () => Promise<string[]> = () => new Promise((_, reject) => { fail = reject; });
    await draw(() => answer());
    expect(text()).toContain('Loading…');
    fail!(new Error('The disk is full.'));
    await vi.waitFor(() => expect(text()).toContain('The routines could not be loaded. The disk is full.'));
    expect(text()).not.toContain('No routines yet.');
    answer = async () => [];
    document.querySelector('button')!.click();
    await vi.waitFor(() => expect(text()).toBe('No routines yet.'));
  });
});
