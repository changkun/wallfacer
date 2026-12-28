<script setup lang="ts">
// What the working copies of the tasks take on the disk, and freeing it.
import { computed, ref } from 'vue';
import { useRouter } from 'vue-router';
import { api } from '../api/client';
import type { Storage, StoredCopy } from '../api/types';
import { ago, bytes } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import SettingsCard from '../ui/SettingsCard.vue';

const storage = useResource((signal) => api<Storage>('GET', '/api/storage', undefined, signal));
const now = useNow();

const AT_FIRST = 20;
const all = ref(false);
const copies = computed(() => storage.data.value?.copies ?? []);
const shown = computed(() => (all.value ? copies.value : copies.value.slice(0, AT_FIRST)));
const total = computed(() => copies.value.reduce((sum, c) => sum + c.bytes, storage.data.value?.others ?? 0));

const isAtWork = (c: StoredCopy) => c.status === 'in_progress' || c.status === 'committing';
const freeing = useAction(async (copy: StoredCopy) => {
  await api('DELETE', `/api/storage/${copy.task}`);
  await storage.reload();
}, { failed: 'The files are still there.', done: () => 'The files are deleted. They come back when the task goes on.', key: (copy) => copy.task });

const workspaces = useWorkspacesStore();
const router = useRouter();
const opening = useAction(async (copy: StoredCopy) => {
  if (!workspaces.isActive(copy.workspace)) await workspaces.activate(copy.workspace);
  await router.push(taskLink(copy.task));
}, { failed: 'The task was not opened.' });
</script>

<template>
  <LoadState v-slot="{ value }" :of="storage" failed="What the tasks take could not be read.">
    <SettingsCard title="Working copies of tasks">
      <template #state><span class="storage-size">{{ bytes(total) }}</span></template>
      <div v-for="copy in shown" :key="copy.task" class="row clickable storage-row">
        <span class="row-main">
          <button type="button" class="row-title storage-open" :disabled="opening.busy()" @click="opening.run(copy)">{{ copy.title }}</button>
          <span class="row-help">{{ copy.name }} · used {{ ago(copy.used_at, now) }}<template v-if="!copy.here"> · files deleted until they are needed</template></span>
        </span>
        <span class="row-end">
          <button v-if="copy.here && !isAtWork(copy)" type="button" class="btn quiet" :aria-label="`Free the space of ${copy.title}`" :disabled="freeing.busy(copy.task)" @click="freeing.run(copy)">Free space</button>
          <span class="storage-size">{{ bytes(copy.bytes) }}</span>
        </span>
      </div>
      <button v-if="copies.length > shown.length" type="button" class="row clickable" @click="all = true"><span class="row-title">Show all {{ copies.length }}</span></button>
      <div v-if="value.others" class="row">
        <span class="row-main"><span class="row-title">In workspaces that are not open</span></span>
        <span class="row-end"><span class="storage-size">{{ bytes(value.others) }}</span></span>
      </div>
      <p v-if="!total" class="row row-help">No task has a working copy.</p>
      <template v-if="total" #foot>After 7 days without use, only the changes of a task are kept. Its files come back when it goes on.</template>
    </SettingsCard>
  </LoadState>
</template>

<style scoped>
.storage-row {
  position: relative;
}
.storage-open {
  text-align: left;
}
/* The whole row opens the task. What is at its end lies over this. */
.storage-open::after {
  content: '';
  position: absolute;
  inset: 0;
}
.storage-row .row-end {
  position: relative;
}
.storage-size {
  min-width: 64px;
  text-align: right;
  font-size: var(--fs-base);
  color: var(--ink-2);
  font-variant-numeric: tabular-nums;
}
</style>
