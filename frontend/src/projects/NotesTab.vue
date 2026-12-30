<script setup lang="ts">
// The notes of a project, the latest first, and the field for another one: at the foot of a phone
// always, and else once it is asked for or while there is no note.
import { computed, nextTick, ref, toRef, watch } from 'vue';
import { useRouter } from 'vue-router';
import { t, tn } from '../i18n';
import { sinceDay } from '../lib/format';
import { noteLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { PHONE, useMedia } from '../lib/useSize';
import NewNote from '../notes/NewNote.vue';
import { useNoteList } from '../notes/noteList';
import type { Entry, Note } from '../notes/server';
import TranscriptDialog from '../notes/TranscriptDialog.vue';
import LoadState from '../ui/LoadState.vue';
import { FIRST } from './projects';

const props = defineProps<{ project: string; words: string; /** No note can begin here. */ closed?: boolean }>();
const noting = defineModel<boolean>('noting', { required: true });

const router = useRouter();
const now = useNow();
const phone = useMedia(PHONE);
const { list, asked } = useNoteList(toRef(props, 'words'));
const mine = computed(() => (list.data.value ?? []).filter((n) => (n.project ?? FIRST) === props.project));
const isNone = computed(() => !!list.data.value && !mine.value.length && !asked.value);

const field = ref<InstanceType<typeof NewNote> | null>(null);
watch(noting, async (on) => {
  if (!on) return;
  await nextTick();
  field.value?.focus();
}, { immediate: true });
function saved() {
  noting.value = false;
  void list.reload();
}

const pasting = ref(false);
const open = (note: Note) => router.push(noteLink(note.id));
const STATE = { writing: t('Summarizing'), failed: t('Not summarized') } as const;
const stateOf = ({ state, open: proposals }: Entry) => (state === 'writing' || state === 'failed' ? STATE[state] : proposals ? tn(proposals, '{0} proposal', '{0} proposals') : '');
</script>

<template>
  <div class="project-notes">
    <NewNote v-if="!closed && (noting || phone || isNone)" ref="field" :project="project" @saved="saved" @transcript="pasting = true" />
    <LoadState :of="list" failed="The notes could not be loaded." :lines="6">
      <ul v-if="mine.length" class="list-rows">
        <li v-for="note in mine" :key="note.id">
          <RouterLink class="list-row" :to="noteLink(note.id)">
            <span class="list-row__name project-notes__name" :title="note.name">{{ note.name }}</span>
            <span class="project-notes__end"><span v-if="stateOf(note)" :class="{ 'project-notes__failed': note.state === 'failed' }">{{ stateOf(note) }} · </span>{{ sinceDay(note.at, now) }}</span>
          </RouterLink>
        </li>
      </ul>
      <p v-else class="list-none">{{ asked ? t('No notes match “{0}”.', asked) : t('No notes yet') }}</p>
    </LoadState>
    <TranscriptDialog v-if="pasting" @close="pasting = false" @done="open" />
  </div>
</template>

<style scoped>
.project-notes {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.project-notes__name {
  flex: 1 1 auto;
}
.project-notes__end {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
}
.project-notes__failed {
  color: var(--warn-ink);
}
</style>
