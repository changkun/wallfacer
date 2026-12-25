<script setup lang="ts">
// What Wallfacer does by itself in the workspace, each with its switch.
import { computed } from 'vue';
import { api } from '../api/client';
import AppSwitch from '../ui/AppSwitch.vue';
import { useAction } from '../ui/action';
import { useConfigStore } from '../stores/config';
import { AUTOMATION, type Automation } from './automation';

const config = useConfigStore();
// Reviews do not run on every system.
const possible = computed(() => AUTOMATION.filter((a) => a.id !== 'review' || config.server?.review_supported !== false));
const saving = useAction(async (id: Automation, on: boolean) => {
  await api('PUT', '/api/config', { [id]: on });
  await config.load();
}, { failed: 'The switch was not changed.', key: (id) => id });
</script>

<template>
  <ul class="automation-switches">
    <li v-for="a in possible" :key="a.id">
      <span>
        <span class="row-title">{{ a.label }}</span>
        <span class="row-help">{{ a.help }}</span>
      </span>
      <AppSwitch :on="config.server?.[a.id] ?? false" :label="a.label" hide-label :busy="saving.busy(a.id)" @change="saving.run(a.id, $event)" />
    </li>
  </ul>
</template>

<style scoped>
.automation-switches {
  margin: 0;
  padding: 0;
  list-style: none;
}
.automation-switches li {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 9px 14px;
}
.automation-switches li + li {
  border-top: 1px solid var(--rule);
}
.automation-switches li > span:first-child {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 2px;
}
.automation-switches .row-title {
  white-space: normal;
}
</style>
