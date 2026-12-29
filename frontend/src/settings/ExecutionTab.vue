<script setup lang="ts">
// How tasks run: what Wallfacer does by itself, how much at a time, whether the
// computer stays awake for it, and the instructions it gives its agents.
import { computed } from 'vue';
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

const keeping = useAction((on: boolean) => save({ keep_awake: on }), { failed: 'The setting was not saved.' });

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
        <NumberSetting label="Parallel tasks" name="Parallel tasks per workspace" :min="1" :value="value.max_parallel_tasks" :save="(n) => save({ max_parallel_tasks: n })" />
        <div class="row">
          <span class="row-main"><span class="row-title">Prompts</span></span>
          <span class="row-end"><button type="button" class="btn quiet" aria-label="Edit prompts" @click="ui.showSystemPrompts = true">Edit…</button></span>
        </div>
        <div class="row">
          <span class="row-main"><span class="row-title">Prevent sleep</span></span>
          <AppSwitch class="row-end" :on="value.keep_awake" label="Prevent sleep" hide-label :busy="keeping.busy()" @change="keeping.run($event)" />
        </div>
        <ChangedSetting
          v-if="value.max_checks" label="Parallel checks" :value="count(value.max_checks)" title="Commands of hooks at the same time, per workspace"
          :reset="() => save({ max_checks: 0 })"
        />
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
