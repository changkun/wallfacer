<script setup lang="ts">
// What runs here: the version, whether there is a newer one, its address, and how the
// server is doing.
import { computed, onActivated } from 'vue';
import { api } from '../api/client';
import type { TaskStatus } from '../api/types';
import { useConfigStore } from '../stores/config';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import BrandMark from '../ui/BrandMark.vue';
import CommandLine from '../ui/CommandLine.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { bytes, count, plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import SettingsCard from '../ui/SettingsCard.vue';
import { useEnv } from './env';

interface Runtime {
  active_containers: number;
  go_heap_alloc_bytes: number;
  task_states: Partial<Record<TaskStatus, number>>;
  container_circuit: { state: string; failures: number };
}

const config = useConfigStore();
// The page can be older than the server, which was updated meanwhile.
const version = computed(() => {
  const is = config.server?.version ?? window.__WALLFACER__?.version;
  return is === 'dev' ? '' : is;
});
const newer = computed(() => config.server?.newer);
const { env, save } = useEnv();
const switching = useAction((on: boolean) => save({ look_for_updates: on }), { failed: 'The setting was not saved.' });
const address = window.location.origin;

const runtime = useResource((signal) => api<Runtime>('GET', '/api/debug/runtime', undefined, signal));
// The tab stays alive while another is looked at, and its numbers grow old.
onActivated(() => { if (!runtime.loading.value) void runtime.reload(); });
const tasks = computed(() => (Object.keys(TASK_STATUS) as TaskStatus[])
  .filter((s) => runtime.data.value?.task_states[s])
  .map((s) => `${count(runtime.data.value!.task_states[s])} ${TASK_STATUS[s].label.toLowerCase()}`)
  .join(', '));
</script>

<template>
  <SettingsCard title="Wallfacer">
    <template #icon><BrandMark :size="44" /></template>
    <div class="row"><span class="row-title">Version</span><span class="row-end">{{ version || 'Development build' }}</span></div>
    <LoadState :of="env" :lines="newer ? 5 : 2" failed="The setting for new versions could not be loaded.">
      <template #default="{ value }">
        <div v-if="newer" class="row">
          <span class="row-main">
            <span class="about-newer">
              {{ newer.version }} is available
              <a class="link" :href="newer.page" target="_blank" rel="noopener noreferrer">What is new <AppIcon name="external" :size="12" /></a>
            </span>
            <template v-if="newer.command">
              <span class="row-help">Stop Wallfacer, run this, and start it again.</span>
              <CommandLine :command="newer.command" />
            </template>
          </span>
        </div>
        <div class="row">
          <span class="row-main">
            <span class="row-title">Look for new versions</span>
            <span class="row-help">{{ version ? 'Asks GitHub once a day, and sends nothing but the question' : 'A development build does not look' }}</span>
          </span>
          <AppSwitch class="row-end" :on="value.look_for_updates" label="Look for new versions" hide-label :disabled="!version" :busy="switching.busy()" @change="switching.run($event)" />
        </div>
      </template>
    </LoadState>
    <div class="row"><span class="row-title">Address</span><span class="row-end">{{ address }}</span></div>
    <div class="row">
      <span class="row-title">Source</span>
      <a class="row-end link" href="https://github.com/changkun/wallfacer" target="_blank" rel="noopener noreferrer">github.com/changkun/wallfacer <AppIcon name="external" /></a>
    </div>
    <div class="row"><span class="row-title">License</span><span class="row-end">MIT</span></div>
    <div class="row">
      <span class="row-title">Copyright</span>
      <span class="row-end about-owner">© 2026 <a href="https://changkun.de" target="_blank" rel="noopener noreferrer" class="link">Changkun Ou</a></span>
    </div>
  </SettingsCard>
  <SettingsCard title="Now">
    <LoadState :of="runtime" :lines="3" failed="The state of the server could not be read.">
      <template #default="{ value }">
        <div class="row"><span class="row-title">Agents running</span><span class="row-end">{{ count(value.active_containers) }}</span></div>
        <div v-if="value.container_circuit.state !== 'closed'" class="row">
          <span class="row-main">
            <span class="row-title">Agents are not started</span>
            <span class="row-help">Starting one failed {{ plural(value.container_circuit.failures, 'time') }} in a row. Wallfacer tries again by itself after a short wait.</span>
          </span>
          <span class="row-end"><span class="state state-warn">Waiting</span></span>
        </div>
        <div v-if="tasks" class="row"><span class="row-title">Tasks in the open workspaces</span><span class="row-end about-tasks">{{ tasks }}</span></div>
        <div class="row"><span class="row-title">Memory used by the server</span><span class="row-end">{{ bytes(value.go_heap_alloc_bytes) }}</span></div>
      </template>
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
.row-end {
  font-size: var(--fs-base);
}
.about-newer {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 12px;
  font-size: var(--fs-base);
}
.about-owner {
  gap: 4px;
}
.about-tasks {
  flex: 1;
  justify-content: flex-end;
  text-align: right;
}
</style>
