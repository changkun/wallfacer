// What is seldom done with a spec, for the menu of its page and of the map.
import type { TaskRecord } from '../api/types';
import { isOver } from '../lib/taskStatus';
import type { Spec } from '../stores/specs';
import type { MenuItem } from '../ui/AppMenu.vue';
import { canArchive, canBreakDown } from './specStatus';
import type { SpecActions } from './useSpecActions';

/** The task is the one that does the work of the spec, if it is known. */
export function specMenu(spec: Spec, task: TaskRecord | null | undefined, actions: SpecActions) {
  const { status, doc } = spec.spec;
  const items = doc ? [] : [
    ...(canBreakDown(spec) ? [{ id: 'breakDown', label: 'Break down', icon: 'branch' } as const] : []),
    ...(status === 'validated' && task ? [{ id: 'undispatch', label: 'Undispatch', icon: 'restore' } as const] : []),
    ...(spec.state === 'complete' ? [{ id: 'reopen', label: 'Reopen', icon: 'refresh', hint: 'Build it again' } as const] : []),
    ...(canArchive(spec) ? [{ id: 'archive', label: 'Archive', icon: 'archive' } as const] : []),
    ...(status === 'archived' ? [{ id: 'unarchive', label: 'Unarchive', icon: 'restore' } as const] : []),
  ] satisfies MenuItem[];
  const does = {
    breakDown: () => actions.breakDown(spec),
    undispatch: () => actions.undispatch(spec, !!task && !isOver(task)),
    reopen: () => actions.reopen(spec),
    archive: () => actions.archive(spec),
    unarchive: () => actions.unarchive(spec),
  };
  return { items, run: (id: keyof typeof does) => { void does[id](); } };
}
