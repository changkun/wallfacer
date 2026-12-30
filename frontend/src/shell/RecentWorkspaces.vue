<script setup lang="ts">
// The workspaces of the computer on the first page, the one opened last first.
import { useRouter } from 'vue-router';
import { workspaceSettings } from '../lib/links';
import { shortPath } from '../lib/workspaceName';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import MarkTile from '../ui/MarkTile.vue';
import { t } from '../i18n';

const router = useRouter();
const workspaces = useWorkspacesStore();
const opening = useAction((id: string) => workspaces.activate(id), { failed: t('The workspace was not opened.') });

/** One without a folder gets one in its settings. */
function open(id: string, folders: string[]) {
  if (folders.length) void opening.run(id);
  else void router.push(workspaceSettings('workspace', id));
}
</script>

<template>
  <section v-if="workspaces.workspaces.length" class="recent" aria-label="Recent">
    <h2>Recent</h2>
    <div class="list-rows">
      <button
        v-for="w in workspaces.workspaces" :key="w.id" type="button" class="list-row"
        :disabled="opening.busy()" :title="w.folders.join('\n')" @click="open(w.id, w.folders)"
      >
        <MarkTile :name="workspaces.partsOf(w.id).label" />
        <span class="list-row__name">{{ workspaces.partsOf(w.id).label }}</span>
        <span class="list-row__beside path-line">{{ w.folders.map(shortPath).join(', ') || t('No folder') }}</span>
      </button>
    </div>
  </section>
</template>

<style scoped>
h2 {
  margin: 0;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  line-height: var(--h-control);
}
</style>
