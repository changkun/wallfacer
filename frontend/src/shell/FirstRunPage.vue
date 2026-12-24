<script setup lang="ts">
// Stands in for a page that needs a workspace while none is open: the first
// time, and after the open one was deleted.
import { useAction } from '../ui/action';
import { shortPath } from '../lib/workspaceName';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import NewWorkspaceForm from './NewWorkspaceForm.vue';

const ui = useUiStore();
const workspaces = useWorkspacesStore();
const opening = useAction((id: string) => workspaces.activate(id), { failed: 'The workspace was not opened.' });

function open(id: string, folders: string[]) {
  if (folders.length) void opening.run(id);
  else ui.editWorkspaceId = id;
}
</script>

<template>
  <main class="first-run">
    <template v-if="workspaces.workspaces.length">
      <h1>Open a workspace</h1>
      <div class="card compact">
        <div class="rows">
          <button
            v-for="w in workspaces.workspaces" :key="w.id" type="button" class="row clickable first-run-row"
            :disabled="opening.busy()" @click="open(w.id, w.folders)"
          >
            <span class="row-main">
              <span class="row-title">{{ workspaces.nameOf(w.id) }}</span>
              <span class="row-help">{{ w.folders.length ? w.folders.map(shortPath).join(', ') : 'Needs a folder' }}</span>
            </span>
          </button>
        </div>
      </div>
      <h2>Or set up a new one</h2>
    </template>
    <h1 v-else>Which folder should the agents work in?</h1>
    <p>Choose your project. It becomes a workspace with its own board. You can add more folders and more workspaces later.</p>
    <NewWorkspaceForm />
  </main>
</template>

<style scoped>
.first-run {
  display: flex;
  flex-direction: column;
  gap: 14px;
  width: min(640px, 100%);
  margin: 0 auto;
  padding: clamp(24px, 12vh, 120px) 20px 40px;
}
.first-run h1,
.first-run h2 {
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: 600;
  letter-spacing: -0.01em;
}
.first-run h2 {
  margin-top: 14px;
  font-size: var(--fs-lg);
}
.first-run p {
  margin: 0;
  line-height: 1.5;
  color: var(--ink-2);
}
.first-run-row {
  width: 100%;
  border-width: 1px 0 0;
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
}
</style>
