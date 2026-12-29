<script setup lang="ts">
// The app does not answer, which comes before everything else on the page.
import { computed, ref } from 'vue';
import { dateTime, time } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import BrokenRow from '../shipping/BrokenRow.vue';
import TakeBackButton from '../shipping/TakeBackButton.vue';
import RepairDialog from './RepairDialog.vue';
import { culpritOf, nameOf, originOf, waitsForMe, type ErrorNote, type Source } from './production';

const props = defineProps<{ note: ErrorNote; source: Source }>();
const emit = defineEmits<{ changed: [] }>();
const now = useNow();
const repairing = ref(false);

const DAY = 24 * 60 * 60 * 1000;
const since = computed(() => (now.value - Date.parse(props.note.fault.first) < DAY ? time(props.note.fault.first) : dateTime(props.note.fault.first, now.value)));
const culprit = computed(() => culpritOf(props.note));
</script>

<template>
  <BrokenRow :title="`${nameOf(source)} is down since ${since}`" :label="`${nameOf(source)} is down`">
    <p>{{ note.fault.title }}<template v-if="note.since"> · it may be down {{ originOf(note) }}</template></p>
    <p v-if="note.repair">Repaired in <RouterLink :to="taskLink(note.repair.task.id)">{{ note.repair.task.title }}</RouterLink></p>
    <template #actions>
      <a class="btn quiet" :href="source.address" target="_blank" rel="noopener">Open it</a>
      <TakeBackButton v-if="culprit" :id="culprit.id" @done="emit('changed')" />
      <button v-if="waitsForMe(note)" type="button" class="btn quiet lead" @click="repairing = true">Fix it</button>
    </template>
  </BrokenRow>
  <RepairDialog v-if="repairing" :note="note" @close="repairing = false" @added="repairing = false; emit('changed')" />
</template>
