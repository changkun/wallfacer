<script setup lang="ts">
// The settings of one workspace. Each change is saved as it is made.
import { computed, reactive, ref, watch } from 'vue';
import AppDialog from '../ui/AppDialog.vue';
import AppSwitch from '../ui/AppSwitch.vue';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { workspaceLabel } from '../lib/workspaceName';
import { useRulesStore } from '../rules/rules';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import WorkspaceHooks from '../hooks/WorkspaceHooks.vue';
import WorkspaceAccepting from './WorkspaceAccepting.vue';
import WorkspaceFolders from './WorkspaceFolders.vue';
import WorkspacePrograms from './WorkspacePrograms.vue';
import WorkspaceRules from './WorkspaceRules.vue';
import WorkspaceTeams from './WorkspaceTeams.vue';
import WorkspaceShipping from '../shipping/WorkspaceShipping.vue';
import TeamSettings from '../team/TeamSettings.vue';

const LIMITS = [
  { id: 'max_parallel', label: 'Parallel tasks', help: 'Leave empty for the default. 0 means no limit.' },
  { id: 'max_test_parallel', label: 'Parallel tests', help: 'Leave empty for the default. 0 means no limit.' },
  { id: 'max_turns_alone', label: 'Automatic turns', help: 'How many times in a row tasks can message each other without you. Default: 5. 0 means no limit.' },
] as const;
type Limit = typeof LIMITS[number]['id'];

const ui = useUiStore();
const workspaces = useWorkspacesStore();
const dialog = useDialogStore();
const rules = useRulesStore();
const here = useOpenWorkspaceStore();

const workspace = computed(() => workspaces.workspaces.find((w) => w.id === ui.editWorkspaceId) ?? null);
const close = () => { ui.editWorkspaceId = null; };

// What the person types stays as it is until it is saved or the dialog closes.
const name = ref('');
const limits = reactive<Record<Limit, string>>({ max_parallel: '', max_test_parallel: '', max_turns_alone: '' });
const wrong = reactive<Record<Limit, boolean>>({ max_parallel: false, max_test_parallel: false, max_turns_alone: false });
watch(() => workspace.value?.id, () => {
  name.value = workspace.value?.name ?? '';
  for (const { id } of LIMITS) {
    limits[id] = workspace.value?.[id]?.toString() ?? '';
    wrong[id] = false;
  }
  saving.clearError();
});

type Patch = Parameters<typeof workspaces.update>[1];
const saving = useAction((id: string, patch: Patch) => workspaces.update(id, patch), {
  failed: 'The change was not saved.', inline: true, key: (_, patch) => Object.keys(patch)[0],
});
const save = (patch: Patch) => { if (workspace.value) void saving.run(workspace.value.id, patch); };

function saveName() {
  if (workspace.value && name.value.trim() !== workspace.value.name) save({ name: name.value.trim() });
}
function saveLimit(id: Limit) {
  const text = String(limits[id]).trim();
  wrong[id] = !/^\d*$/.test(text);
  if (!wrong[id]) save({ [id]: text === '' ? null : Number(text) });
}

async function addFolder(path: string) {
  const { id, folders } = workspace.value!;
  const after = await workspaces.update(id, { folders: [...folders, path] });
  if (after.folders.length === folders.length) throw new Error('This folder is already in the workspace.');
}

const deletion = useAction((id: string) => workspaces.remove(id), {
  failed: 'The workspace was not deleted.', done: 'The workspace was deleted.',
});
async function remove() {
  const w = workspace.value;
  if (!w) return;
  const sure = await dialog.confirm({
    title: `Delete workspace ${workspaces.nameOf(w.id)}?`,
    message: 'This permanently deletes its tasks, chats, notes and working copies. Changes that are not merged yet are lost. The folders themselves are not deleted.',
    confirmLabel: 'Delete workspace',
    danger: true,
  });
  if (sure && await deletion.run(w.id)) close();
}
</script>

<template>
  <AppDialog :open="workspace !== null" size="wide" title="Workspace settings" :description="workspace ? workspaces.nameOf(workspace.id) : ''" @close="close">
    <template v-if="workspace">
      <p v-if="saving.error.value" class="workspace-error" role="alert">{{ saving.error.value }}</p>
      <div class="card">
        <div class="rows">
          <label class="row">
            <span class="row-main"><span class="row-title">Name</span></span>
            <span class="row-end workspace-name-field">
              <input v-model="name" class="field" type="text" :placeholder="workspaceLabel('', workspace.folders)" autocomplete="off" @change="saveName" @keydown.enter.prevent="saveName">
            </span>
          </label>
          <label v-for="l in LIMITS" :key="l.id" class="row">
            <span class="row-main">
              <span class="row-title">{{ l.label }}</span>
              <span class="row-help" :class="{ 'workspace-error': wrong[l.id] }" :role="wrong[l.id] ? 'alert' : undefined">
                {{ wrong[l.id] ? 'Enter a whole number, or leave it empty.' : l.help }}
              </span>
            </span>
            <span class="row-end workspace-limit-field">
              <input v-model="limits[l.id]" class="field" type="text" inputmode="numeric" :aria-invalid="wrong[l.id]" @change="saveLimit(l.id)">
            </span>
          </label>
          <div class="row">
            <span class="row-main">
              <span class="row-title">Share notes with agents</span>
              <span class="row-help">Agents can read the notes of this workspace.</span>
            </span>
            <span class="row-end">
              <AppSwitch :on="!workspace.notes_hidden" label="Share notes with agents" hide-label :busy="saving.busy('notes_hidden')" @change="save({ notes_hidden: !$event })" />
            </span>
          </div>
        </div>
      </div>

      <TeamSettings :workspace="workspace" :open="workspaces.isActive(workspace.id)" :busy="saving.busy" @save="save" />

      <template v-if="rules.here && workspaces.isActive(workspace.id)">
        <h3 class="workspace-heading">Rules of {{ rules.here.organization }}</h3>
        <WorkspaceRules :of="rules.here" />
      </template>

      <h3 class="workspace-heading">Folders</h3>
      <WorkspaceFolders
        :folders="workspace.folders" :busy="saving.busy('folders')" :add="addFolder"
        @remove="save({ folders: workspace.folders.filter((f) => f !== $event) })"
      />

      <template v-if="workspace.folders.length">
        <h3 class="workspace-heading">Start command</h3>
        <WorkspacePrograms :workspace="workspace" :save="(programs) => workspaces.update(workspace!.id, { programs })" />
        <h3 class="workspace-heading">Hooks</h3>
        <WorkspaceHooks :workspace="workspace" :save="(patch) => workspaces.update(workspace!.id, patch)" />
        <h3 class="workspace-heading">Shipping</h3>
        <WorkspaceShipping :workspace="workspace" :open="workspaces.isActive(workspace.id)" @save="save" />
        <h3 class="workspace-heading">Accepting work</h3>
        <WorkspaceAccepting :workspace="workspace" :busy="saving.busy" @save="save" />
        <template v-if="here.state?.linear">
          <h3 class="workspace-heading">Linear teams</h3>
          <WorkspaceTeams :workspace="workspace" :busy="saving.busy('linear_teams')" @save="save" />
        </template>
      </template>
    </template>
    <template #foot>
      <button type="button" class="btn ghost danger workspace-delete" :disabled="deletion.busy()" @click="remove">Delete workspace…</button>
      <button type="button" class="btn" @click="close">Done</button>
    </template>
  </AppDialog>
</template>

<style scoped>
.workspace-name-field {
  width: min(320px, 70%);
}
.workspace-limit-field {
  width: 72px;
}
.workspace-limit-field .field {
  text-align: right;
}
.workspace-heading {
  margin: 16px 0 8px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.workspace-error {
  margin: 0 0 10px;
  color: var(--err-ink);
}
.row-help.workspace-error {
  margin: 0;
}
.workspace-delete {
  margin-right: auto;
}
</style>
