<script setup lang="ts">
// How much runs in a workspace at the same time. An empty field shows the number that holds
// then, which is the one under Settings > Execution.
import { computed } from 'vue';
import type { Workspace } from '../../api/types';
import NumberSetting from '../NumberSetting.vue';
import { call } from '../../stores/call';
import { useWorkspacesStore } from '../../stores/workspaces';
import { useResource } from '../../ui/resource';
import SettingsCard from '../../ui/SettingsCard.vue';

const props = defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();

const settings = useResource((signal) => call('GET /api/env', { signal }));
const limits = computed(() => [
  { id: 'max_parallel', label: 'Tasks', fallback: settings.data.value?.max_parallel_tasks?.toString() ?? 'Default' },
  { id: 'max_test_parallel', label: 'Tests', fallback: settings.data.value?.max_test_parallel_tasks?.toString() ?? 'Default' },
] as const);
const save = (id: 'max_parallel' | 'max_test_parallel', n: number | null) => workspaces.update(props.workspace.id, { [id]: n });
</script>

<template>
  <SettingsCard title="Parallel">
    <NumberSetting
      v-for="l in limits" :key="l.id" :label="l.label" :value="workspace[l.id]" :min="0" zero="No limit" :fallback="l.fallback"
      :save="(n) => save(l.id, n)" :clear="() => save(l.id, null)"
    />
  </SettingsCard>
</template>
