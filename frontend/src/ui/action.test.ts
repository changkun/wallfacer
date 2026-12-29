import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import { useAction } from './action';
import { useToastStore } from './toast';

beforeEach(() => setActivePinia(createPinia()));
const messages = () => useToastStore().toasts.map((t) => `${t.kind}: ${t.message}`);

describe('useAction', () => {
  it('runs once at a time for each thing it acts on', async () => {
    const finish: (() => void)[] = [];
    const work = vi.fn((_id: string) => new Promise<void>((r) => finish.push(r)));
    const start = useAction(work, { failed: 'The task was not started.', key: (id) => id });
    const first = start.run('a');
    expect(await start.run('a')).toBe(false);
    const other = start.run('b');
    expect(work).toHaveBeenCalledTimes(2);
    expect([start.busy('a'), start.busy('c'), start.busy()]).toEqual([true, false, true]);
    finish.forEach((f) => f());
    expect(await first && await other).toBe(true);
    expect(start.busy()).toBe(false);
    expect(messages()).toEqual([]);
  });

  it('says what did not happen, and why', async () => {
    const start = useAction(() => Promise.reject(new Error('All 3 agents are busy.')), { failed: 'The task was not started.' });
    expect(await start.run()).toBe(false);
    expect(messages()).toEqual(['error: The task was not started. All 3 agents are busy.']);
    expect(start.busy()).toBe(false);
  });

  it('keeps the failure beside the form when asked, until the next try', async () => {
    let ok = false;
    const save = useAction(async () => { if (!ok) throw new Error('The name is taken.'); }, { failed: 'Not saved.', inline: true });
    await save.run();
    expect(save.error.value).toBe('Not saved. The name is taken.');
    expect(messages()).toEqual([]);
    ok = true;
    await save.run();
    expect(save.error.value).toBe('');
  });

  it('offers to take it back, and says when that fails', async () => {
    const undo = vi.fn().mockRejectedValue(new Error('It was deleted.'));
    const archive = useAction(async (n: number) => n * 2, { failed: 'Not archived.', done: (r) => `${r} tasks archived.`, undo });
    await archive.run(2);
    const [toast] = useToastStore().toasts;
    expect(toast.message).toBe('4 tasks archived.');
    toast.action!.run();
    await vi.waitFor(() => expect(messages()).toEqual(['error: Undo failed. It was deleted.']));
    expect(undo).toHaveBeenCalledWith(4, 2);
  });

  it('shows the way to what was made', async () => {
    const open = vi.fn();
    const add = useAction(async (n: number) => n * 2, { failed: 'Not added.', done: 'Added.', next: (r, n) => ({ label: `Open ${r}`, run: () => open(n) }) });
    await add.run(2);
    const [toast] = useToastStore().toasts;
    expect([toast.message, toast.action!.label]).toEqual(['Added.', 'Open 4']);
    toast.action!.run();
    expect(open).toHaveBeenCalledWith(2);
  });
});
