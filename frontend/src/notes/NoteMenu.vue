<script setup lang="ts">
// What else can be done with an open note: having the team read it, and deleting it.
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { NOTES } from '../lib/links';
import { useTeamStore } from '../team/team';
import { useAction } from '../ui/action';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { useDialogStore } from '../ui/dialog';
import { titleOf } from './facts';
import { deleteNote, readNote, shareNote, takeNoteBack, type Note } from './server';
import { canTakeBack, isCopy } from './shared';

const props = defineProps<{ note: Note; /** Saves what was typed. */ save: () => Promise<void> }>();
const emit = defineEmits<{ change: [Note]; gone: [] }>();
const router = useRouter();
const dialog = useDialogStore();
const team = useTeamStore();

const items = computed(() => [
  ...(team.board && !props.note.shared ? [{ id: 'share', label: 'Share with the team', icon: 'team', hint: props.note.transcript || props.note.sound?.state ? 'Without its recording and transcript' : undefined } as const] : []),
  ...(canTakeBack(props.note, team) ? [{ id: 'takeBack', label: 'Stop sharing', icon: 'team' } as const] : []),
  ...(isCopy(props.note) ? [] : [{ id: 'delete', label: 'Delete note', icon: 'trash', danger: true } as const]),
] satisfies MenuItem[]);

async function leave() {
  emit('gone');
  await router.push(NOTES);
}
const sharing = useAction(async () => {
  await props.save();
  emit('change', await shareNote(props.note.id));
}, { failed: 'The note is not shared.', done: 'The note is shared with the team.' });
const takingBack = useAction(async () => {
  await props.save();
  await takeNoteBack(props.note.id);
  const { you } = team.board!.view;
  if (props.note.shared?.from && props.note.shared.from !== you) await leave();
  else emit('change', await readNote(props.note.id));
}, { failed: 'The note is still shared.', done: 'The note is not shared any more.' });
const deleting = useAction(async () => {
  await deleteNote(props.note.id);
  await leave();
}, { failed: 'The note was not deleted.', done: 'The note was deleted.' });
async function remove() {
  const sure = await dialog.confirm({
    title: `Delete “${titleOf(props.note)}”?`,
    message: `Its text, its transcript and its recording are deleted for good${props.note.shared ? ', and the team loses it, too' : ''}. Tasks and specs that came of it stay.`,
    confirmLabel: 'Delete the note', danger: true,
  });
  if (sure) void deleting.run();
}
const busy = computed(() => [sharing, takingBack, deleting].some((a) => a.busy()));
const does = { share: () => sharing.run(), takeBack: () => takingBack.run(), delete: remove };
</script>

<template>
  <AppMenu v-if="items.length" :items="items" label="More for this note" button-class="icon-btn" :disabled="busy" @select="does[$event]()" />
</template>
