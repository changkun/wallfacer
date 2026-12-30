<script setup lang="ts">
// The sound of a note, for as long as it is kept.
import { t } from '../i18n';
import { dateTime, playTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { deleteSound, soundOf, type Note } from './server';

const props = defineProps<{ note: Note }>();
const emit = defineEmits<{ change: [Note] }>();
const now = useNow();
const dialog = useDialogStore();

const deleting = useAction(async () => emit('change', await deleteSound(props.note.id)), { failed: t('The recording was not deleted.') });
async function remove() {
  const sure = await dialog.confirm({
    title: t('Delete recording?'), message: t('It will be permanently deleted. The transcript is kept.'), confirmLabel: t('Delete'), danger: true,
  });
  if (sure) void deleting.run();
}
</script>

<template>
  <section class="sound" aria-label="Recording">
    <audio :key="note.sound!.since" class="sound__player" controls preload="none" :src="soundOf(note)" />
    <p class="sound__until">{{ playTime(note.sound!.seconds ?? 0) }}{{ note.sound!.until ? ` · ${t('deleted on {0}', dateTime(note.sound!.until, now))}` : '' }}</p>
    <button type="button" class="btn quiet danger at-end" :disabled="deleting.busy()" @click="remove">Delete</button>
  </section>
</template>

<style scoped>
.sound {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 12px;
  margin-bottom: 16px;
}
.sound__player {
  flex: 1 1 260px;
  min-width: 0;
  height: 36px;
}
.sound__until {
  flex: 1 1 200px;
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
