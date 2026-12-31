// The task or the spec that something to do became, and how far that is.
import { computed, watch } from 'vue';
import type { TaskShipping } from '../api/types.gen';
import { t } from '../i18n';
import { type Glyph } from '../lib/labels';
import { specLink, taskLink } from '../lib/links';
import { statusOf } from '../plan/specStatus';
import { call } from '../stores/call';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useResource } from '../ui/resource';
import { useWhileSeen } from '../ui/whileSeen';
import { farOf, isOpen } from './facts';
import type { Proposal } from './server';
import { stateOf } from '../task/state';

const EVERY_MS = 30_000;

interface Made {
  to: ReturnType<typeof taskLink>;
  name: string;
  glyph?: Glyph;
  /** "In progress", "On main", or '' while nothing is known. */
  far: string;
}

export function useMade(of: () => Proposal) {
  const tasks = useTaskStore();
  const specs = useSpecStore();
  watch(() => [of().task, of().same?.kind === 'task' ? of().same!.id : ''], (ids) => {
    for (const id of ids) if (id) tasks.load(id).catch(() => { /* It stays unknown. */ });
  }, { immediate: true });
  watch(() => of().spec, (spec) => { if (spec && !specs.loaded) void specs.fetchTree(); }, { immediate: true });

  const task = computed(() => (of().task ? tasks.find(of().task!) : undefined));
  const shipping = useResource<TaskShipping>(async (signal) => {
    if (!task.value?.branch_name) return { ways: [] };
    return call('GET /tasks/{id}/shipping', { id: task.value.id, signal });
  }, { reloadOn: [() => task.value?.branch_name, () => task.value?.status] });
  useWhileSeen(() => { if (shipping.data.value?.ways.length) void shipping.reload(); }, EVERY_MS);

  /** Null while nothing was made of it, or when that is gone. */
  const made = computed((): Made | null => {
    const { spec, task: id, title } = of();
    if (spec) {
      const now = specs.find(spec.id, spec.folder);
      const state = now && statusOf(now);
      return { to: specLink(spec.id, spec.folder), name: now?.spec.title || spec.title || spec.id, glyph: state?.glyph, far: state?.label ?? '' };
    }
    if (!id || isOpen(of(), () => task.value === null)) return null;
    const state = task.value && stateOf(task.value);
    const shipped = farOf(shipping.data.value?.ways ?? []);
    const far = shipping.error.value ? t('The status could not be loaded.') : shipped && task.value?.status === 'done' ? shipped : [state?.label, shipped].filter(Boolean).join(t(', ', { as: 'between facts' }));
    return { to: taskLink(id), name: task.value ? taskName(task.value) : title, glyph: state?.glyph, far };
  });
  return made;
}
