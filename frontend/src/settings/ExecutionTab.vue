<script setup lang="ts">
// How tasks run: what Wallfacer does by itself, how much at a time, and whether the
// computer stays awake for it.
import { computed } from 'vue';
import AutomationSwitches from '../board/AutomationSwitches.vue';
import { t } from '../i18n';
import { useAction } from '../ui/action';
import AppSwitch from '../ui/AppSwitch.vue';
import LoadState from '../ui/LoadState.vue';
import { count } from '../lib/format';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import ChangedSetting from './ChangedSetting.vue';
import { useEnv } from './env';
import NumberSetting from './NumberSetting.vue';
import SettingsCard from '../ui/SettingsCard.vue';

const workspace = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
/** Whose a setting is that is not the same in all of them. */
const whose = computed(() => (workspaces.workspaces.length > 1 ? t('Workspace {0}', workspaces.activeName) : ''));
const { env, save } = useEnv();

const keeping = useAction((on: boolean) => save({ keep_awake: on }), { failed: t('The setting was not saved.') });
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
</template>

<style scoped>
.execution__whose {
  min-width: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
}
</style>
