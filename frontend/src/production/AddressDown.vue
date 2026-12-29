<script setup lang="ts">
// The app does not answer, which comes before everything else on the page.
import { computed, ref } from 'vue';
import { sinceTime } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ShippingRow from '../shipping/ShippingRow.vue';
import TakeBackButton from '../shipping/TakeBackButton.vue';
import RepairDialog from './RepairDialog.vue';
import { culpritOf, errorFact, nameOf, originOf, waitsForMe, type ErrorNote, type Source } from './production';

const props = defineProps<{ note: ErrorNote; source: Source }>();
const emit = defineEmits<{ changed: [] }>();
const now = useNow();
const repairing = ref(false);

const waits = computed(() => waitsForMe(props.note));
const fact = computed(() => (props.note.repair ? errorFact(props.note, now.value)
  : { dot: 'err' as const, text: `Since ${sinceTime(props.note.fault.first, now.value)}, ${props.note.fault.title}` }));
const culprit = computed(() => culpritOf(props.note));
</script>

<template>
  <ShippingRow :dot="fact.dot" :name="`${nameOf(source)} is down`" :fact="fact.text" more="Details">
    <button v-if="waits" type="button" class="btn quiet lead" title="Opens a new task for it" @click="repairing = true">Fix</button>
    <template #below>
      <p>{{ note.fault.title }}<template v-if="note.since">, possibly {{ originOf(note) }}</template></p>
      <p v-if="note.repair">Fix: <RouterLink :to="taskLink(note.repair.task.id)">{{ note.repair.task.title }}</RouterLink></p>
    </template>
    <template #acts>
      <a class="btn quiet" :href="source.address" target="_blank" rel="noopener">Open</a>
      <TakeBackButton v-if="culprit" :id="culprit.id" @done="emit('changed')" />
    </template>
  </ShippingRow>
  <RepairDialog v-if="repairing" :note="note" @close="repairing = false" @added="repairing = false; emit('changed')" />
</template>
