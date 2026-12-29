<script setup lang="ts">
// Stands in for a page that needs a workspace while none is open: the first
// time, and after the open one was deleted.
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { useAction } from '../ui/action';
import { workspaceSettings } from '../lib/links';
import { shortPath } from '../lib/workspaceName';
import { useWorkspacesStore } from '../stores/workspaces';
import AppIcon from '../ui/AppIcon.vue';
import { usePageHeading } from '../ui/bar';
import FolderChooser from './FolderChooser.vue';
import WorkspacesProblem from './WorkspacesProblem.vue';
import { useOpenFolder } from './openFolder';

usePageHeading(() => true);
const router = useRouter();
const workspaces = useWorkspacesStore();
const openFolder = useOpenFolder();
/** The folder that Wallfacer was started in, unless it is among the workspaces. */
const here = computed(() => (workspaces.workspaces.some((w) => w.folders.includes(workspaces.startedIn)) ? '' : workspaces.startedIn));
const openingHere = useAction(() => openFolder(here.value), { failed: 'The folder was not opened.' });
const opening = useAction((id: string) => workspaces.activate(id), { failed: 'The workspace was not opened.' });

function open(id: string, folders: string[]) {
  if (folders.length) void opening.run(id);
  else void router.push(workspaceSettings('workspace', id));
}
</script>

<template>
  <main class="first-run">
    <h1>Open a folder to get started</h1>
    <button v-if="here" type="button" class="btn lg first-run-here" :disabled="openingHere.busy()" :title="here" @click="openingHere.run()">
      <AppIcon name="folder" :size="16" /><span>Open{{ ' ' }}</span><span class="path-line">{{ shortPath(here) }}</span>
    </button>
    <FolderChooser :primary="!here" :label="here ? 'Open another folder…' : 'Open folder…'" verb="Open" failed="The folder was not opened." :use="openFolder" />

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
              <span v-if="!w.folders.length" class="row-help">No folder</span>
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
.first-run-here {
  align-self: flex-start;
  max-width: 100%;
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
