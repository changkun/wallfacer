<script setup lang="ts">
// Stands in for a page that needs a workspace while none is open: the first
// time, and after the open one was deleted.
import { useAction } from '../ui/action';
import { shortPath } from '../lib/workspaceName';
import { useUiStore } from '../stores/ui';
import { useWorkspacesStore } from '../stores/workspaces';
import FolderChooser from './FolderChooser.vue';
import WorkspacesProblem from './WorkspacesProblem.vue';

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
    <h1>Which folder should the agents work in?</h1>
    <p>Choose your project. It becomes a workspace with its own board. You can add more folders and more workspaces later.</p>
    <FolderChooser primary label="Open a folder…" verb="Open" failed="The folder was not opened." :use="workspaces.openFolder" />

    <WorkspacesProblem />
    <template v-if="workspaces.workspaces.length">
      <h2>Recent</h2>
      <div class="card">
        <div class="rows">
          <button
            v-for="w in workspaces.workspaces" :key="w.id" type="button" class="row clickable first-run-row"
            :disabled="opening.busy()" :title="w.folders.join('\n')" @click="open(w.id, w.folders)"
          >
            <span class="row-main">
              <span class="row-title">{{ workspaces.partsOf(w.id).label }}</span>
              <span v-for="path in w.folders" :key="path" class="row-help path-line">{{ shortPath(path) }}</span>
              <span v-if="!w.folders.length" class="row-help">Needs a folder</span>
            </span>
          </button>
        </div>
      </div>
    </template>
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
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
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
