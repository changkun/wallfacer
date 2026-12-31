<script setup lang="ts">
// What Wallfacer does by itself in the open workspace, each with its switch.
import { ref } from 'vue';
import type { AutomationSwitches, ReleaseRhythm } from '../api/types.gen';
import { t } from '../i18n';
import { RHYTHM } from '../lib/labels';
import { call } from '../stores/call';
import AppSelect from '../ui/AppSelect.vue';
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
const RHYTHMS = (Object.keys(RHYTHM) as ReleaseRhythm[]).map((value) => ({ value, label: RHYTHM[value] }));

async function set(body: Partial<AutomationSwitches>) {
  const before = workspace.state;
  const now = await call('PUT /automation', { body });
  // Into the state that was changed: another one that the stream has told meanwhile is as new.
  if (before) before.automation = now;
}
const saving = useAction((id: Automation, to: boolean | ReleaseRhythm) => set({ [id]: to }), { failed: t('The setting was not saved.'), key: (id) => id });

/** Whether the switch for issues was pressed while there was no label yet. */
const asked = ref(false);
const labelling = useAction((label: string) => set({ issues: !!label, issue_label: label }), { failed: t('Not saved.'), inline: true });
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
  <ul class="rows automation-switches">
    <li v-for="a in rows" :key="a.id">
      <label v-if="a.id === 'release'" class="automation-switches__one" :title="a.does">
        <span class="automation-switches__name">{{ a.label }}</span>
        <AppSelect
          small :model-value="automation.release ? workspace.state!.automation.release : 'off'" :options="RHYTHMS" :aria-label="a.label"
          :disabled="!!rules.against(a.id) || saving.busy(a.id)" @update:model-value="saving.run(a.id, $event)"
        />
      </label>
      <AppSwitch
        v-else class="automation-switches__one" :on="automation[a.id]" :label="a.label" :title="a.does" :disabled="!!rules.against(a.id)"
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
  padding: 0;
  list-style: none;
}
.automation-switches__one {
  display: flex;
  align-items: center;
  width: 100%;
  min-height: var(--h-control);
  padding: 0 14px;
  border-radius: var(--r-sm);
}
.automation-switches__one:hover:not(:disabled) {
  background: var(--bg-hover);
}
/* The arrow of the choice ends where the switches do. */
.automation-switches .words-only {
  margin-right: -6px;
}
label.automation-switches__one:has(:enabled) {
  cursor: pointer;
}
.automation-switches__name {
  flex: 1;
}
.automation-switches__more {
  padding: 0 14px 6px;
}
.automation-switches summary {
  white-space: normal;
  cursor: pointer;
}
.automation-switches details p {
  margin: 4px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  overflow-wrap: anywhere;
}
/* On a phone they lie on one piece, as every group of settings does. */
@media (max-width: 860px) {
  .automation-switches__one,
  .automation-switches__more {
    padding-inline: var(--phone-side);
    border-radius: 0;
  }
  .automation-switches > li + li {
    background: linear-gradient(var(--rule), var(--rule)) right top / calc(100% - var(--phone-side)) 1px no-repeat;
  }
}
</style>
