<script setup lang="ts">
// How much goes on in a workspace at once and without its person. An empty field shows the number
// that holds then, which is the one under Settings > Execution where there is one.
import { computed } from 'vue';
import type { Workspace } from '../../api/types';
import NumberSetting from '../NumberSetting.vue';
import { call } from '../../stores/call';
import { useWorkspacesStore } from '../../stores/workspaces';
import { useResource } from '../../ui/resource';

const props = defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();

const settings = useResource((signal) => call('GET /api/env', { signal }));
const limits = computed(() => [
  { id: 'max_parallel', label: 'Parallel tasks', fallback: settings.data.value?.max_parallel_tasks?.toString() ?? 'Default' },
  { id: 'max_test_parallel', label: 'Parallel tests', fallback: settings.data.value?.max_test_parallel_tasks?.toString() ?? 'Default' },
  { id: 'max_turns_alone', label: 'Turns without you before a pause', fallback: '5' },
] as const);
const save = (id: 'max_parallel' | 'max_test_parallel' | 'max_turns_alone', n: number | null) => workspaces.update(props.workspace.id, { [id]: n });
</script>

<template>
  <NumberSetting
    v-for="l in limits" :key="l.id" :label="l.label" :value="workspace[l.id]" :min="0" zero="No limit" :fallback="l.fallback"
    :save="(n) => save(l.id, n)" :clear="() => save(l.id, null)"
  />
</template>
