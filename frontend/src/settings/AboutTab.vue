<script setup lang="ts">
// What runs here: the version and its address, and how the server is doing.
import { computed, onActivated } from 'vue';
import { api } from '../api/client';
import type { TaskStatus } from '../api/types';
import AppIcon from '../ui/AppIcon.vue';
import BrandMark from '../ui/BrandMark.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { bytes, count, plural } from '../lib/format';
import { TASK_STATUS } from '../lib/labels';
import { useConfigStore } from '../stores/config';
import SettingsCard from './SettingsCard.vue';

interface Runtime {
  active_containers: number;
  go_heap_alloc_bytes: number;
  task_states: Partial<Record<TaskStatus, number>>;
  container_circuit: { state: string; failures: number };
}

const version = window.__WALLFACER__?.version;
const address = window.location.origin;

const config = useConfigStore();
const runtime = useResource((signal) => api<Runtime>('GET', '/api/debug/runtime', undefined, signal), { forgetOn: [() => config.workspaceId] });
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
    <div class="row"><span class="row-title">Address</span><span class="row-end">{{ address }}</span></div>
    <div class="row">
      <span class="row-title">Source</span>
      <a class="row-end link" href="https://github.com/changkun/wallfacer" target="_blank" rel="noopener noreferrer">github.com/changkun/wallfacer <AppIcon name="external" /></a>
    </div>
    <div class="row">
      <span class="row-title">License</span>
      <span class="row-end about-license">MIT, © 2026 <a href="https://changkun.de" target="_blank" rel="noopener noreferrer" class="link">Changkun Ou</a></span>
    </div>
  </SettingsCard>
  <SettingsCard title="Now">
    <LoadState :of="runtime" failed="The state of the server could not be read.">
      <template #default="{ value }">
        <div class="row"><span class="row-title">Agents running</span><span class="row-end">{{ count(value.active_containers) }}</span></div>
        <div v-if="value.container_circuit.state !== 'closed'" class="row">
          <span class="row-main">
            <span class="row-title">Agents are not started</span>
            <span class="row-help">Starting one failed {{ plural(value.container_circuit.failures, 'time') }} in a row. Wallfacer tries again by itself after a short wait.</span>
          </span>
          <span class="row-end"><span class="pill pill-warn">Waiting</span></span>
        </div>
        <div v-if="tasks" class="row"><span class="row-title">Tasks in this workspace</span><span class="row-end about-tasks">{{ tasks }}</span></div>
        <div class="row"><span class="row-title">Memory used by the server</span><span class="row-end">{{ bytes(value.go_heap_alloc_bytes) }}</span></div>
      </template>
    </LoadState>
  </SettingsCard>
</template>

<style scoped>
.row-end {
  font-size: var(--fs-base);
}
.about-license {
  gap: 4px;
}
.about-tasks {
  flex: 1;
  justify-content: flex-end;
  text-align: right;
}
</style>
