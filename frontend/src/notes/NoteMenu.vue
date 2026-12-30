<script setup lang="ts">
// What else can be done with an open note: having the team read it, and deleting it.
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { t } from '../i18n';
import { NOTES } from '../lib/links';
import { useTeamStore } from '../team/team';
import { useAction } from '../ui/action';
import type { MenuItem } from '../ui/AppMenu.vue';
import BarMenu from '../ui/BarMenu.vue';
import { useDialogStore } from '../ui/dialog';
import { deleteNote, readNote, shareNote, takeNoteBack, type Note } from './server';
import { canTakeBack, isCopy } from './shared';

const props = defineProps<{ note: Note; /** Saves what was typed. */ save: () => Promise<void> }>();
const emit = defineEmits<{ change: [Note]; gone: [] }>();
const router = useRouter();
const dialog = useDialogStore();
const team = useTeamStore();

const items = computed(() => [
  ...(team.board && !props.note.shared ? [{ id: 'share', label: t('Share'), icon: 'team', hint: props.note.transcript || props.note.sound?.state ? t('Without its recording and transcript') : undefined } as const] : []),
  ...(canTakeBack(props.note, team) ? [{ id: 'takeBack', label: t('Stop sharing'), icon: 'team' } as const] : []),
  ...(isCopy(props.note) ? [] : [{ id: 'delete', label: t('Delete'), icon: 'trash', danger: true } as const]),
] satisfies MenuItem[]);

async function leave() {
  emit('gone');
  await router.push(NOTES);
}
const sharing = useAction(async () => {
  await props.save();
  emit('change', await shareNote(props.note.id));
}, { failed: t('The note was not shared.'), done: t('Note shared with the team.') });
const takingBack = useAction(async () => {
  await props.save();
  await takeNoteBack(props.note.id);
  const { you } = team.board!.view;
  if (props.note.shared?.from && props.note.shared.from !== you) await leave();
  else emit('change', await readNote(props.note.id));
}, { failed: t('The note is still shared.'), done: t('Note no longer shared.') });
const deleting = useAction(async () => {
  await deleteNote(props.note.id);
  await leave();
}, { failed: t('The note was not deleted.'), done: t('Note deleted.') });
async function remove() {
  const sure = await dialog.confirm({
    title: t('Delete “{0}”?', props.note.name),
    message: props.note.shared
      ? t('Its text, transcript and recording will be permanently deleted, also for the team. Its tasks and specs are kept.')
      : t('Its text, transcript and recording will be permanently deleted. Its tasks and specs are kept.'),
    confirmLabel: t('Delete'), danger: true,
  });
  if (sure) void deleting.run();
}
const busy = computed(() => [sharing, takingBack, deleting].some((a) => a.busy()));
const does = { share: () => sharing.run(), takeBack: () => takingBack.run(), delete: remove };
</script>

<template>
  <BarMenu v-if="items.length" :items="items" label="More actions" button-class="icon-btn" :disabled="busy" @select="does[$event]()" />
</template>
