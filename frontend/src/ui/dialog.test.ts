import { describe, it, expect, beforeEach } from 'vitest';
import { setActivePinia, createPinia } from 'pinia';
import { useDialogStore } from './dialog';

describe('dialog store', () => {
  beforeEach(() => setActivePinia(createPinia()));

  it('opening a second dialog resolves the first as false', async () => {
    const d = useDialogStore();
    const first = d.confirm({ message: 'first' });
    const second = d.confirm({ message: 'second' });
    await expect(first).resolves.toBe(false);
    expect(d.active?.message).toBe('second');
    d.accept();
    await expect(second).resolves.toBe(true);
  });

  it('alert() uses defaults and single-button mode', () => {
    const d = useDialogStore();
    d.alert('heads up', 'Notice');
    expect(d.active).toMatchObject({ message: 'heads up', title: 'Notice', alert: true, confirmLabel: 'OK' });
  });

  it('prompt() resolves with null on dismiss', async () => {
    const d = useDialogStore();
    const p = d.prompt({ message: 'name?', initial: 'x' });
    d.dismiss();
    await expect(p).resolves.toBeNull();
  });

  it('opening confirm over prompt resolves prompt as null', async () => {
    const d = useDialogStore();
    const first = d.prompt({ message: 'name?', initial: 'a' });
    d.confirm({ message: 'sure?' });
    await expect(first).resolves.toBeNull();
  });
});
