<script setup lang="ts">
// What Wallfacer does by itself in the open workspace, each with its switch.
import { computed } from 'vue';
import { call } from '../stores/call';
import AppSwitch from '../ui/AppSwitch.vue';
import { useAction } from '../ui/action';
import { useRulesStore } from '../rules/rules';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { AUTOMATION, useAutomation, useStopped, type Automation } from './automation';

const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const automation = useAutomation();
const stopped = useStopped();
const rules = useRulesStore();
const possible = computed(() => AUTOMATION.filter(({ id }) => {
  if (id === 'review') return config.server?.review_supported !== false; // not on every system
  if (id === 'repair' || id === 'revise') return !!workspace.state?.github?.length;
  return true;
}));
const saving = useAction(async (id: Automation, on: boolean) => {
  const before = workspace.state;
  const now = await call('PUT /automation', { body: { [id]: on } });
  // Into the state that was changed: another one that the stream has told meanwhile is as new.
  if (before) before.automation = now;
}, { failed: 'The switch was not changed.', key: (id) => id });
</script>

<template>
  <ul class="automation-switches">
    <li v-for="a in possible" :key="a.id">
      <span>
        <span class="row-title">{{ a.label }}</span>
        <details v-if="stopped.has(a.id)">
          <summary class="state state-warn">Stopped by an error, tries again soon</summary>
          <p>{{ stopped.get(a.id) }}</p>
        </details>
        <span v-else class="row-help">{{ rules.against(a.id) ? `Off by a rule of ${rules.against(a.id)}` : a.help }}</span>
      </span>
      <AppSwitch :on="automation[a.id]" :label="a.label" hide-label :busy="saving.busy(a.id)" :disabled="!!rules.against(a.id)" @change="saving.run(a.id, $event)" />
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
.automation-switches summary {
  cursor: pointer;
}
.automation-switches details p {
  margin: 4px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
}
</style>
