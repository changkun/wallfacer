import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import { useSpecStore, type SpecNode } from './specs';
import { useToastStore } from '../ui/toast';

function node(path: string): SpecNode {
  return { path, spec: {}, children: [], is_leaf: true, depth: 0 };
}

describe('the first spec of a workspace', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.useFakeTimers();
  });

  it('does not fire on the initial load even when specs already exist', () => {
    const specs = useSpecStore();
    const toast = useToastStore();

    expect(specs.tree.length).toBe(0);
    specs.applyTree({ nodes: [node('specs/local/foo.md'), node('specs/local/bar.md')] });

    vi.advanceTimersByTime(200);
    expect(specs.focusedSpecPath).toBe('');
    expect(toast.toasts).toHaveLength(0);
  });

  it('exposes independent per-folder groups', () => {
    const specs = useSpecStore();
    specs.applyTree({
      nodes: [node('specs/local/foo.md')],
      groups: [
        { workspace: '/a', label: 'a', nodes: [node('specs/local/foo.md')], progress: { 'specs/local': { Complete: 1, Total: 2 } }, index: null },
        { workspace: '/b', label: 'b', nodes: [node('specs/local/foo.md')], progress: { 'specs/local': { Complete: 0, Total: 3 } }, index: null },
      ],
    });
    expect(specs.treeGroups.length).toBe(2);
    expect(specs.treeGroups[0].workspace).toBe('/a');
    expect(specs.treeGroups[1].workspace).toBe('/b');
    expect(specs.treeGroups[0].progress['specs/local'].Total).toBe(2);
    expect(specs.treeGroups[1].progress['specs/local'].Total).toBe(3);
  });

  it('fires focus + toast when the first spec is created after an empty load', () => {
    const specs = useSpecStore();
    const toast = useToastStore();

    // Initial load: empty workspace establishes the baseline.
    specs.applyTree({ nodes: [] });
    vi.advanceTimersByTime(200);
    expect(toast.toasts).toHaveLength(0);

    // User creates their first spec; a later snapshot delivers it.
    specs.applyTree({ nodes: [node('specs/local/foo.md'), node('specs/local/bar.md')] });

    vi.advanceTimersByTime(130);
    expect(specs.focusedSpecPath).toBe('specs/local/bar.md'); // sorted first

    vi.advanceTimersByTime(40);
    expect(toast.toasts).toHaveLength(1);
    expect(toast.toasts[0].message).toContain('specs/local/bar.md');
  });

  it('does not fire again on updates after the first creation', () => {
    const specs = useSpecStore();
    const toast = useToastStore();
    specs.applyTree({ nodes: [] }); // baseline
    specs.applyTree({ nodes: [node('a.md')] }); // first creation
    vi.advanceTimersByTime(200);
    expect(toast.toasts).toHaveLength(1);

    specs.applyTree({ nodes: [node('a.md'), node('b.md')] });
    vi.advanceTimersByTime(200);
    expect(toast.toasts).toHaveLength(1); // unchanged
  });

  it('does not fire when the snapshot remains empty', () => {
    const specs = useSpecStore();
    const toast = useToastStore();
    specs.applyTree({ nodes: [] });
    vi.advanceTimersByTime(200);
    specs.applyTree({ nodes: [] });
    vi.advanceTimersByTime(200);
    expect(toast.toasts).toHaveLength(0);
  });
});
