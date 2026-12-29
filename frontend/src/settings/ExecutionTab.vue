<script setup lang="ts">
// How tasks run: what Wallfacer does by itself, how much at a time, whether the
// computer stays awake for it, and the instructions it gives its agents.
import { computed } from 'vue';
import type { EnvConfig } from '../api/types';
import AutomationSwitches from '../board/AutomationSwitches.vue';
import { useAction } from '../ui/action';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import { count } from '../lib/format';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import BackfillSetting from './BackfillSetting.vue';
import ChangedSetting from './ChangedSetting.vue';
import { useEnv } from './env';
import NumberSetting from './NumberSetting.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const workspace = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
/** Whose a setting is that is not the same in all of them. */
const whose = computed(() => (workspaces.workspaces.length > 1 ? `Workspace ${workspaces.activeName}` : ''));
const ui = useUiStore();
const { env, save } = useEnv();

interface NumberRow { id: keyof EnvConfig; label: string; name?: string; min: number }
const TASKS: NumberRow = { id: 'max_parallel_tasks', label: 'Parallel tasks', name: 'Parallel tasks per workspace', min: 1 };
const REVIEW: NumberRow[] = [
  { id: 'review_forks', label: 'Critics', min: 1 },
  { id: 'review_rounds', label: 'Rounds', name: 'Maximum rounds', min: 1 },
  { id: 'review_cost_cap', label: 'Tokens', name: 'Maximum tokens', min: 1 },
];
const keeping = useAction((on: boolean) => save({ keep_awake: on }), { failed: 'The setting was not saved.' });
const saveNumber = (row: NumberRow) => (n: number) => save({ [row.id]: n });

async function titles(limit: number) {
  const { queued, total_without_title: lacking } = await call('POST /tasks/generate-titles', { body: { limit } });
  return { queued, lacking };
}
async function summaries(limit: number) {
  const { queued, total_without_oversight: lacking } = await call('POST /tasks/generate-oversight', { body: { limit } });
  return { queued, lacking };
}
</script>

<template>
  <SettingsCard v-if="workspace.state" title="Automation">
    <template v-if="whose" #state><span class="execution__whose">{{ whose }}</span></template>
    <AutomationSwitches />
  </SettingsCard>
  <LoadState :of="env" failed="The settings could not be loaded.">
    <template #default="{ value }">
      <SettingsCard title="Agents">
        <NumberSetting v-bind="TASKS" :value="value.max_parallel_tasks" :save="saveNumber(TASKS)" />
        <div class="row">
          <span class="row-main"><span class="row-title">Prompts</span></span>
          <span class="row-end"><button type="button" class="btn quiet" aria-label="Edit prompts" @click="ui.showSystemPrompts = true">Edit…</button></span>
        </div>
        <div class="row">
          <span class="row-main"><span class="row-title">Prevent sleep</span></span>
          <AppSwitch class="row-end" :on="value.keep_awake" label="Prevent sleep" hide-label :busy="keeping.busy()" @change="keeping.run($event)" />
        </div>
        <ChangedSetting
          v-if="value.max_test_parallel_tasks" label="Parallel tests" :value="count(value.max_test_parallel_tasks)" title="Parallel tests per workspace"
          :reset="() => save({ max_test_parallel_tasks: 0 })"
        />
      </SettingsCard>
      <SettingsCard title="Review">
        <NumberSetting v-for="row in REVIEW" :key="row.id" v-bind="row" :value="Number(value[row.id])" :save="saveNumber(row)" />
      </SettingsCard>
    </template>
  </LoadState>
  <SettingsCard v-if="workspace.state" title="Older tasks">
    <template v-if="whose" #state><span class="execution__whose">{{ whose }}</span></template>
    <BackfillSetting
      :write="titles" many="Titles" none="Every task has a title."
    />
    <BackfillSetting
      :write="summaries" many="Summaries" none="Every finished task has a summary."
    />
  </SettingsCard>
</template>

<style scoped>
.execution__whose {
  min-width: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
}
</style>
