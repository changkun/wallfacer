<script setup lang="ts">
// The app does not answer, which comes before everything else on the page.
import { computed, ref } from 'vue';
import { t } from '../i18n';
import { sinceTime } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ShippingRow from '../shipping/ShippingRow.vue';
import TakeBackButton from '../shipping/TakeBackButton.vue';
import RepairDialog from './RepairDialog.vue';
import { culpritOf, errorFact, nameOf, originOf, titleOf, type ErrorNote, type Source } from './production';

const props = defineProps<{ note: ErrorNote; source: Source }>();
const emit = defineEmits<{ changed: [] }>();
const now = useNow();
const repairing = ref(false);

const fact = computed(() => (props.note.repair ? errorFact(props.note, now.value)
  : { dot: 'err' as const, text: t('Since {0}, {1}', sinceTime(props.note.fault.first, now.value), titleOf(props.note.fault)) }));
const culprit = computed(() => culpritOf(props.note));
</script>

<template>
  <ShippingRow :dot="fact.dot" :name="t('{0} is down', nameOf(source))" :fact="fact.text" opens="details">
    <button v-if="note.waits" type="button" class="btn quiet lead" title="Opens a new task for it" @click="repairing = true">Fix</button>
    <template #below>
      <p>{{ note.since ? t('{0}, possibly {1}', titleOf(note.fault), originOf(note)) : titleOf(note.fault) }}</p>
      <p v-if="note.repair">Fix: <RouterLink :to="taskLink(note.repair.task.id)">{{ note.repair.task.title }}</RouterLink></p>
    </template>
    <template #acts>
      <a class="btn quiet" :href="source.address" target="_blank" rel="noopener">Open</a>
      <TakeBackButton v-if="culprit" :id="culprit.id" @done="emit('changed')" />
    </template>
  </ShippingRow>
  <RepairDialog v-if="repairing" :note="note" @close="repairing = false" @added="repairing = false; emit('changed')" />
</template>
