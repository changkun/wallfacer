<script setup lang="ts">
// The workspaces of the computer on the first page, the one opened last first.
import { useRouter } from 'vue-router';
import { workspaceSettings } from '../lib/links';
import { shortPath } from '../lib/workspaceName';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';

const router = useRouter();
const workspaces = useWorkspacesStore();
const opening = useAction((id: string) => workspaces.activate(id), { failed: 'The workspace was not opened.' });

/** One without a folder gets one in its settings. */
function open(id: string, folders: string[]) {
  if (folders.length) void opening.run(id);
  else void router.push(workspaceSettings('workspace', id));
}
</script>

<template>
  <section v-if="workspaces.workspaces.length" class="recent" aria-label="Recent">
    <h2>Recent</h2>
    <div class="card">
      <div class="rows">
        <button
          v-for="w in workspaces.workspaces" :key="w.id" type="button" class="row clickable recent__row"
          :disabled="opening.busy()" :title="w.folders.join('\n')" @click="open(w.id, w.folders)"
        >
          <span class="row-main">
            <span class="row-title">{{ workspaces.partsOf(w.id).label }}</span>
            <span v-for="path in w.folders" :key="path" class="row-help path-line">{{ shortPath(path) }}</span>
            <span v-if="!w.folders.length" class="row-help">No folder</span>
          </span>
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped>
h2 {
  margin: 0 0 8px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.recent__row {
  width: 100%;
  border-width: 1px 0 0;
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
}
</style>
