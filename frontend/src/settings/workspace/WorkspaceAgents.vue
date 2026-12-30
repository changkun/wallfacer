<script setup lang="ts">
// How much the agents of a workspace do at the same time, and what else somebody has changed
// for them. The empty field shows the number that holds then, the one under Settings › Execution.
import { computed } from 'vue';
import type { Workspace } from '../../api/types';
import { t } from '../../i18n';
import { count } from '../../lib/format';
import { call } from '../../stores/call';
import { useWorkspacesStore } from '../../stores/workspaces';
import { useResource } from '../../ui/resource';
import SettingsCard from '../../ui/SettingsCard.vue';
import ChangedSetting from '../ChangedSetting.vue';
import NumberSetting from '../NumberSetting.vue';

const props = defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();
const save = (change: Parameters<typeof workspaces.update>[1]) => workspaces.update(props.workspace.id, change);

const settings = useResource((signal) => call('GET /api/env', { signal }));
const usual = computed(() => settings.data.value?.max_parallel_tasks?.toString() ?? t('Default'));
const limit = (n: number) => (n ? count(n) : t('No limit'));
</script>

<template>
  <SettingsCard title="Agents">
    <NumberSetting
      label="Parallel tasks" :value="workspace.max_parallel" :min="0" zero="No limit" :fallback="usual"
      :save="(n) => save({ max_parallel: n })" :clear="() => save({ max_parallel: null })"
    />
    <ChangedSetting v-if="workspace.max_checks !== undefined" label="Parallel checks" :value="limit(workspace.max_checks)" :reset="() => save({ max_checks: null })" />
    <ChangedSetting
      v-if="workspace.max_turns_alone !== undefined" label="Unattended turns" title="Turns in a row before a task waits for you" :value="limit(workspace.max_turns_alone)"
      :reset="() => save({ max_turns_alone: null })"
    />
    <ChangedSetting v-if="workspace.notes_hidden" label="Read notes" value="Off" :reset="() => save({ notes_hidden: false })" />
  </SettingsCard>
</template>
