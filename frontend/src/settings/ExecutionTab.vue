<script setup lang="ts">
// How tasks run: what Wallfacer does by itself, how much at a time, whether the
// computer stays awake for it, and the instructions it gives its agents.
import type { EnvConfig } from '../api/types';
import AutomationSwitches from '../board/AutomationSwitches.vue';
import { useAction } from '../ui/action';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import { call } from '../stores/call';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import BackfillSetting from './BackfillSetting.vue';
import { useEnv } from './env';
import NumberSetting from './NumberSetting.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const workspace = useOpenWorkspaceStore();
const ui = useUiStore();
const { env, save } = useEnv();

interface NumberRow { id: keyof EnvConfig; label: string; help: string; min: number; max?: number }
const LIMITS: NumberRow[] = [
  { id: 'max_parallel_tasks', label: 'Parallel tasks', min: 1, help: 'Per workspace. Can be changed in the workspace settings.' },
  { id: 'max_test_parallel_tasks', label: 'Parallel tests', min: 1, help: 'Counted separately from tasks' },
  { id: 'oversight_interval', label: 'Minutes between summaries', min: 0, max: 120, help: '0 means only when the task stops' },
];
const REVIEW: NumberRow[] = [
  { id: 'review_forks', label: 'Critics', min: 1, help: 'Agents that look for problems in a change' },
  { id: 'review_rounds', label: 'Rounds', min: 1, help: 'Maximum replies between critic and author' },
  { id: 'review_cost_cap', label: 'Token limit', min: 1, help: 'The review stops without a result when it is reached' },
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
  <SettingsCard title="Automation">
    <AutomationSwitches v-if="workspace.state" />
  </SettingsCard>
  <LoadState :of="env" failed="The settings could not be loaded.">
    <template #default="{ value }">
      <SettingsCard title="Limits">
        <NumberSetting v-for="row in LIMITS" :key="row.id" v-bind="row" :value="Number(value[row.id])" :save="saveNumber(row)" />
      </SettingsCard>
      <SettingsCard title="Computer">
        <div class="row">
          <span class="row-main">
            <span class="row-title">Prevent sleep</span>
            <span class="row-help">While Wallfacer is running and the lid is open</span>
          </span>
          <AppSwitch class="row-end" :on="value.keep_awake" label="Prevent sleep" hide-label :busy="keeping.busy()" @change="keeping.run($event)" />
        </div>
      </SettingsCard>
      <SettingsCard title="Review">
        <NumberSetting v-for="row in REVIEW" :key="row.id" v-bind="row" :value="Number(value[row.id])" :save="saveNumber(row)" />
      </SettingsCard>
    </template>
  </LoadState>
  <SettingsCard title="Agents">
    <div class="row">
      <span class="row-main">
        <span class="row-title">System prompts</span>
        <span class="row-help">Instructions for all agents</span>
      </span>
      <span class="row-end">
        <button type="button" class="btn quiet" aria-label="Edit system prompts" @click="ui.showSystemPrompts = true">Edit…</button>
      </span>
    </div>
  </SettingsCard>
  <SettingsCard v-if="workspace.state" title="Older tasks">
    <BackfillSetting
      label="Generate missing titles" :write="titles"
      many="Titles" none="Every task has a title."
    />
    <BackfillSetting
      label="Generate missing summaries" :write="summaries"
      many="Summaries" none="Every finished task has a summary."
    />
  </SettingsCard>
</template>
