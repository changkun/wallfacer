<script setup lang="ts">
// Deletes a workspace with all that it has done, once the person has read what goes with it.
import { useRouter } from 'vue-router';
import type { Workspace } from '../../api/types';
import { t, tn } from '../../i18n';
import { BOARD } from '../../lib/links';
import { useWorkspacesStore } from '../../stores/workspaces';
import { useAction } from '../../ui/action';
import { useDialogStore } from '../../ui/dialog';

const props = defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();
const dialog = useDialogStore();
const router = useRouter();

/** How many specs are in the app of folders that no other workspace has: they go with this one. */
const lostSpecs = (w: Workspace) => w.folders
  .filter((f) => !workspaces.workspaces.some((other) => other.id !== w.id && other.folders.includes(f)))
  .reduce((sum, f) => sum + w.specs_at[f].kept, 0);

const deleting = useAction(async (id: string) => {
  await workspaces.remove(id);
  await router.replace(BOARD); // the page of what is gone is none to come back to
}, { failed: t('The workspace was not deleted.'), done: t('The workspace was deleted.') });

async function ask() {
  const { workspace } = props;
  const specs = lostSpecs(workspace);
  const sure = await dialog.confirm({
    title: t('Delete {0}?', workspaces.nameOf(workspace.id)),
    message: specs
      ? tn(
        specs,
        'This permanently deletes its tasks, chats, notes, working copies and {0} spec in the app. Changes that are not merged yet are lost. The folders themselves are not deleted.',
        'This permanently deletes its tasks, chats, notes, working copies and {0} specs in the app. Changes that are not merged yet are lost. The folders themselves are not deleted.',
      )
      : t('This permanently deletes its tasks, chats, notes and working copies. Changes that are not merged yet are lost. The folders themselves are not deleted.'),
    confirmLabel: t('Delete'),
    danger: true,
  });
  if (sure) await deleting.run(workspace.id);
}
</script>

<template>
  <div class="group"><div class="group-foot"><button type="button" class="btn quiet danger at-edge" :disabled="deleting.busy()" @click="ask">Delete workspace…</button></div></div>
</template>
