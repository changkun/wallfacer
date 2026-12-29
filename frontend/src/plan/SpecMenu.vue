<script setup lang="ts">
// What is seldom done with the spec that is open, in the bar over it.
import { computed } from 'vue';
import type { TaskRecord } from '../api/types';
import { isOver } from '../lib/taskStatus';
import type { Spec } from '../stores/specs';
import type { MenuItem } from '../ui/AppMenu.vue';
import BarMenu from '../ui/BarMenu.vue';
import InBar from '../ui/InBar.vue';
import { canArchive, canBreakDown } from './specStatus';
import type { SpecActions } from './useSpecActions';

const props = defineProps<{
  spec: Spec;
  /** The one that does its work, if it is known. */
  task: TaskRecord | null | undefined;
  /** Its code has changed since, which is answered on the page. */
  outdated: boolean;
  actions: SpecActions;
}>();

const items = computed(() => {
  const { status, doc } = props.spec.spec;
  if (doc) return [];
  return [
    ...(canBreakDown(props.spec) ? [{ id: 'breakDown', label: 'Break down', icon: 'branch' } as const] : []),
    ...(status === 'validated' && props.task ? [{ id: 'undispatch', label: 'Undispatch', icon: 'restore' } as const] : []),
    ...(status === 'complete' && !props.outdated ? [{ id: 'markStale', label: 'Mark stale', icon: 'refresh', hint: 'Build it again' } as const] : []),
    ...(canArchive(props.spec) ? [{ id: 'archive', label: 'Archive', icon: 'archive' } as const] : []),
    ...(status === 'archived' ? [{ id: 'unarchive', label: 'Unarchive', icon: 'restore' } as const] : []),
  ] satisfies MenuItem[];
});
const does = {
  breakDown: () => props.actions.breakDown(props.spec),
  undispatch: () => props.actions.undispatch(props.spec, !!props.task && !isOver(props.task)),
  markStale: () => props.actions.markStale(props.spec),
  archive: () => props.actions.archive(props.spec),
  unarchive: () => props.actions.unarchive(props.spec),
};
</script>

<template>
  <InBar place="tools"><BarMenu v-if="items.length" :items="items" label="More actions" :disabled="actions.busy()" @select="does[$event]()" /></InBar>
</template>
