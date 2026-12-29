<script setup lang="ts">
// One error of production: how often it happens, where it comes from, and what can be done.
// What is below the line says all of it, with links, so the line has only the name meanwhile.
import { computed, ref } from 'vue';
import { ago, count, dateTime, plural } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ShippingRow from '../shipping/ShippingRow.vue';
import TakeBackButton from '../shipping/TakeBackButton.vue';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import RepairDialog from './RepairDialog.vue';
import { beforeTasks, culpritOf, errorFact, waitsForMe, type ErrorNote } from './production';

const props = defineProps<{ note: ErrorNote; /** It is among those that nobody has to look at. */ old?: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const now = useNow();
const repairing = ref(false);
const open = ref(false);

const fact = computed(() => (props.old && !props.note.aside ? { dot: 'none' as const, text: 'Older error' } : errorFact(props.note, now.value)));
const line = computed(() => (open.value ? '' : [props.note.fault.count && `${count(props.note.fault.count)}×`, fact.value.text].filter(Boolean).join(' · ')));
const waits = computed(() => waitsForMe(props.note) && !props.old);
const often = computed(() => {
  const { count: times, people, first, last } = props.note.fault;
  const how = [times && plural(times, 'time'), people && `for ${people === 1 ? 'one person' : `${count(people)} people`}`].filter(Boolean).join(' ');
  return [how, `first ${ago(first, now.value)}`, `last ${ago(last, now.value)}`].filter(Boolean).join(', ');
});
const culprit = computed(() => culpritOf(props.note));

const puttingAside = useAction(async () => {
  const { source, fault } = props.note;
  await call('POST /production/sources/{source}/errors/{error}/aside', { source, error: fault.id });
  emit('changed');
}, { failed: 'The error was not ignored.' });
</script>

<template>
  <ShippingRow v-model:open="open" :dot="fact.dot" :name="note.fault.title" :fact="line" :hint="dateTime(note.fault.last, now)" more="Details">
    <button v-if="waits || old" type="button" class="btn quiet" :class="{ lead: !old }" title="Opens a new task for it" @click="repairing = true">Fix</button>
    <template #below>
      <p>{{ often }}</p>
      <p v-if="note.fault.at.length"><code v-for="place in note.fault.at" :key="place" class="place">{{ place }}</code></p>
      <p v-if="note.repair">
        {{ note.repair.stage === 'in_work' ? 'Being fixed in' : `${fact.text}:` }}
        <RouterLink :to="taskLink(note.repair.task.id)">{{ note.repair.task.title }}</RouterLink>
      </p>
      <p v-if="note.since">
        {{ beforeTasks(note) }}
        <template v-for="(task, i) in note.tasks" :key="task.id">{{ i ? ', ' : '' }}<RouterLink :to="taskLink(task.id)">{{ task.title }}</RouterLink></template>
      </p>
    </template>
    <template #acts>
      <a v-if="note.fault.url" class="btn quiet" :href="note.fault.url" target="_blank" rel="noopener" aria-label="Open error">Open</a>
      <TakeBackButton v-if="culprit" :id="culprit.id" @done="$emit('changed')" />
      <button v-if="waits" type="button" class="btn quiet" title="Ignore until it happens in a newer release" :disabled="puttingAside.busy()" @click="puttingAside.run()">Ignore</button>
    </template>
  </ShippingRow>
  <RepairDialog v-if="repairing" :note="note" @close="repairing = false" @added="repairing = false; $emit('changed')" />
</template>

<style scoped>
.place {
  display: block;
}
</style>
