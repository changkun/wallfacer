import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createApp, effectScope, h, nextTick, ref } from 'vue';
import { createPinia, setActivePinia } from 'pinia';
import { ApiError } from '../api/client';
import { connection } from '../../tests/page';
import { useResource } from './resource';
import LoadState from './LoadState.vue';

const scopes: ReturnType<typeof effectScope>[] = [];
function scoped<T>(f: () => T): T {
  const s = effectScope();
  scopes.push(s);
  return s.run(f)!;
}
beforeEach(() => { setActivePinia(createPinia()); });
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

const noAnswer = () => new ApiError(0, null, 'Wallfacer does not answer.', 'unreachable');
describe('a server that was away', () => {
  it('is asked again for what it did not answer, and only for that', async () => {
    await connection('back');
    const load = vi.fn().mockRejectedValueOnce(noAnswer()).mockResolvedValue(['a']);
    const refused = vi.fn().mockRejectedValue(new ApiError(500, null, 'It broke.'));
    const missed = scoped(() => useResource<string[]>(load));
    const broken = scoped(() => useResource<string[]>(refused));
    await vi.waitFor(() => expect(broken.error.value).toBe('It broke.'));
    await connection('away');
    expect(load).toHaveBeenCalledTimes(1);
    await connection('back');
    await vi.waitFor(() => expect(missed.data.value).toEqual(['a']));
    expect(missed.error.value).toBe('');
    await connection('away');
    await connection('back');
    await nextTick();
    expect([load.mock.calls.length, refused.mock.calls.length]).toEqual([2, 1]);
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
    expect(document.querySelector('[role="status"][aria-label="Loading"]')).toBeTruthy();
    fail!(new Error('The disk is full.'));
    await vi.waitFor(() => expect(text()).toContain('The routines could not be loaded. The disk is full.'));
    expect(text()).not.toContain('No routines yet.');
    answer = async () => [];
    document.querySelector('button')!.click();
    await vi.waitFor(() => expect(text()).toBe('No routines yet.'));
  });

  it('leaves it to the bar over the page to say that the server is away', async () => {
    await connection('back');
    let answer: () => Promise<string[]> = async () => { throw noAnswer(); };
    await draw(() => answer());
    await vi.waitFor(() => expect(text()).toContain('The routines could not be loaded. Wallfacer does not answer.'));
    await connection('away');
    expect(text()).toBe('');
    expect(document.querySelector('[role="status"][aria-label="Loading"]')).not.toBeNull();
    expect(document.querySelector('button, [role="alert"]')).toBeNull();
    answer = async () => ['a'];
    await connection('back');
    await vi.waitFor(() => expect(text()).toBe('a'));
  });

  it('shows what was loaded before as it was while the server is away', async () => {
    await connection('back');
    let of!: ReturnType<typeof useResource<string[]>>;
    const load = vi.fn().mockResolvedValueOnce(['a']).mockRejectedValue(noAnswer());
    const app = createApp({
      setup() {
        of = useResource<string[]>(load);
        return () => h(LoadState as never, { of, failed: 'The routines could not be loaded.' }, { default: ({ value }: { value: string[] }) => value.join() });
      },
    });
    app.mount(document.body.appendChild(document.createElement('div')));
    await vi.waitFor(() => expect(text()).toBe('a'));
    await connection('away');
    await of.reload();
    await nextTick();
    expect(text()).toBe('a');
  });
});
