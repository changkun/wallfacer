<script setup lang="ts">
// How tasks run: what Wallfacer does by itself, how much at a time, whether the
// computer stays awake for it, and the instructions it gives its agents.
import type { EnvConfig } from '../api/types';
import AutomationSwitches from '../board/AutomationSwitches.vue';
import { useAction } from '../ui/action';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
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
  { id: 'max_parallel_tasks', label: 'Tasks at the same time', min: 1, help: 'A workspace can have a number of its own.' },
  { id: 'max_test_parallel_tasks', label: 'Tests at the same time', min: 1, help: 'Counted apart from the tasks. A workspace can have a number of its own.' },
  { id: 'oversight_interval', label: 'Minutes between summaries', min: 0, max: 120, help: 'How often a running task is summarized. 0: only when it stops.' },
];
const REVIEW: NumberRow[] = [
  { id: 'review_forks', label: 'Critics', min: 1, help: 'How many agents look for faults in the change, each on its own.' },
  { id: 'review_rounds', label: 'Rounds', min: 1, help: 'How often a critic and the agent that defends the change may answer each other.' },
  { id: 'review_cost_cap', label: 'Tokens for a review', min: 1, help: 'A review that has used this many stops without a result.' },
];
const keeping = useAction((on: boolean) => save({ keep_awake: on }), { failed: 'The setting was not saved.' });
const saveNumber = (row: NumberRow) => (n: number) => save({ [row.id]: n });
</script>

<template>
  <SettingsCard title="Automation">
    <AutomationSwitches v-if="workspace.state" />
  </SettingsCard>
  <LoadState :of="env" failed="The other settings could not be loaded.">
    <template #default="{ value }">
      <SettingsCard title="Limits">
        <NumberSetting v-for="row in LIMITS" :key="row.id" v-bind="row" :value="Number(value[row.id])" :save="saveNumber(row)" />
      </SettingsCard>
      <SettingsCard title="Computer">
        <div class="row">
          <span class="row-main">
            <span class="row-title">Keep it awake</span>
            <span class="row-help">While Wallfacer runs. The screen can still turn off, and a closed laptop still sleeps.</span>
          </span>
          <AppSwitch class="row-end" :on="value.keep_awake" label="Keep the computer awake" hide-label :busy="keeping.busy()" @change="keeping.run($event)" />
        </div>
      </SettingsCard>
      <SettingsCard title="Review">
        <NumberSetting v-for="row in REVIEW" :key="row.id" v-bind="row" :value="Number(value[row.id])" :save="saveNumber(row)" />
      </SettingsCard>
    </template>
  </LoadState>
  <SettingsCard title="Agents’ instructions">
    <div class="row">
      <span class="row-main">
        <span class="row-title">System prompts</span>
        <span class="row-help">What Wallfacer tells its agents, for example how to test a change or write a commit message.</span>
      </span>
      <span class="row-end">
        <button type="button" class="btn quiet" aria-label="Edit the system prompts" @click="ui.showSystemPrompts = true">Edit…</button>
      </span>
    </div>
  </SettingsCard>
  <SettingsCard v-if="workspace.state" title="Older tasks">
    <BackfillSetting
      label="Write missing titles" help="For tasks that have none." :path="inWorkspace('/tasks/generate-titles')" total="total_without_title"
      many="Titles" none="Every task has a title."
    />
    <BackfillSetting
      label="Write missing summaries" help="For finished tasks that have none." :path="inWorkspace('/tasks/generate-oversight')" total="total_without_oversight"
      many="Summaries" none="Every finished task has a summary."
    />
  </SettingsCard>
</template>
