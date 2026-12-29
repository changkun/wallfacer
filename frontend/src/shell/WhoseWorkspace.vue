<script setup lang="ts">
// Asks to whom a new workspace belongs, when this computer has joined several organizations.
import { computed } from 'vue';
import { shortPath } from '../lib/workspaceName';
import { ONLY_YOU, useOrganizationsStore } from '../stores/organizations';
import { useUiStore } from '../stores/ui';
import { useAction } from '../ui/action';
import AppDialog from '../ui/AppDialog.vue';
import { useOpenFolder } from './openFolder';

const ui = useUiStore();
const organizations = useOrganizationsStore();
const openFolder = useOpenFolder();
const folder = computed(() => ui.folderToGive);
const close = () => { ui.folderToGive = null; };
const opening = useAction(async (organization: string) => {
  if (folder.value) await openFolder(folder.value.path, { organization, look: folder.value.look });
}, { failed: 'The folder was not opened.', inline: true });
async function give(organization: string) {
  if (await opening.run(organization)) close();
}
</script>

<template>
  <AppDialog :open="!!folder" title="Owner" :description="folder ? shortPath(folder.path) : ''" @close="close">
    <p v-if="opening.error.value" class="whose__error" role="alert">{{ opening.error.value }}</p>
    <div class="card"><div class="rows">
      <button v-for="o in [...organizations.list, ONLY_YOU]" :key="o.id" type="button" class="row clickable whose__row" :disabled="opening.busy()" @click="give(o.id)">
        <span class="row-title">{{ o.name }}</span>
      </button>
    </div></div>
  </AppDialog>
</template>

<style scoped>
.whose__row {
  width: 100%;
  border-width: 1px 0 0;
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
}
.whose__error {
  margin: 0 0 10px;
  color: var(--err-ink);
}
</style>
