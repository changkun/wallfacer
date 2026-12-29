<script setup lang="ts">
// What Wallfacer does by itself in the open workspace, each with its switch.
import { ref } from 'vue';
import type { AutomationSwitches } from '../api/types.gen';
import { call } from '../stores/call';
import AppSwitch from '../ui/AppSwitch.vue';
import { useAction } from '../ui/action';
import { useRulesStore } from '../rules/rules';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useAutomation, useRows, useStopped, type Automation } from './automation';
import IssueLabel from './IssueLabel.vue';

const workspace = useOpenWorkspaceStore();
const automation = useAutomation();
const stopped = useStopped();
const rules = useRulesStore();
const rows = useRows();

async function set(body: Partial<AutomationSwitches>) {
  const before = workspace.state;
  const now = await call('PUT /automation', { body });
  // Into the state that was changed: another one that the stream has told meanwhile is as new.
  if (before) before.automation = now;
}
const saving = useAction((id: Automation, on: boolean) => set({ [id]: on }), { failed: 'The setting was not saved.', key: (id) => id });

/** Whether the switch for issues was pressed while there was no label yet. */
const asked = ref(false);
const labelling = useAction((label: string) => set({ issues: !!label, issue_label: label }), { failed: 'Not saved.', inline: true });
async function label(to: string) {
  if (await labelling.run(to)) asked.value = false;
}

function press(id: Automation, on: boolean) {
  if (id !== 'issues' || workspace.state?.automation.issue_label) return void saving.run(id, on);
  labelling.clearError();
  asked.value = !asked.value;
}
</script>

<template>
  <ul class="automation-switches">
    <li v-for="a in rows" :key="a.id">
      <AppSwitch
        class="automation-switches__one" :on="automation[a.id]" :label="a.label" :title="a.does" :disabled="!!rules.against(a.id)"
        :busy="saving.busy(a.id) || a.id === 'issues' && labelling.busy()" @change="press(a.id, $event)"
      />
      <div v-if="stopped.has(a.id) || rules.against(a.id) || a.id === 'issues' && (asked || automation.issues)" class="automation-switches__more">
        <details v-if="stopped.has(a.id)">
          <summary class="state state-warn">Stopped by an error. Retrying soon.</summary>
          <p>{{ stopped.get(a.id) }}</p>
        </details>
        <span v-else-if="rules.against(a.id)" class="row-help">Off by a rule of {{ rules.against(a.id) }}</span>
        <IssueLabel
          v-if="a.id === 'issues' && (asked || automation.issues)" :label="workspace.state!.automation.issue_label" :asked="asked"
          :busy="labelling.busy()" :error="labelling.error.value" @save="label"
        />
      </div>
    </li>
  </ul>
</template>

<style scoped>
.automation-switches {
  margin: 0;
  padding: 6px 0;
  list-style: none;
}
.automation-switches__one {
  display: flex;
  width: 100%;
  min-height: max(32px, var(--touch));
  padding: 0 14px;
}
.automation-switches__one:hover:not(:disabled) {
  background: var(--bg-hover);
}
.automation-switches__more {
  padding: 0 14px 6px;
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
