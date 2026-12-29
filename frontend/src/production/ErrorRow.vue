<script setup lang="ts">
// One error of production: how often it happens, where it comes from, and what can be done.
import { computed, ref } from 'vue';
import { ago, count, dateTime, plural } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ShippingRow from '../shipping/ShippingRow.vue';
import TakeBackButton from '../shipping/TakeBackButton.vue';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import RepairDialog from './RepairDialog.vue';
import { culpritOf, errorFact, originOf, waitsForMe, type ErrorNote } from './production';

const props = defineProps<{ note: ErrorNote; /** It is among those that nobody has to look at. */ old?: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const now = useNow();
const repairing = ref(false);

const fact = computed(() => (props.old && !props.note.aside ? { dot: 'none' as const, text: 'Older than its source here' } : errorFact(props.note, now.value)));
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
}, { failed: 'The error is still in the list.' });
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :state="fact.text" :name="note.fault.title" :mark="note.fault.count ? `${count(note.fault.count)}×` : undefined"
    :fact="fact.text" :hint="dateTime(note.fault.last, now)" more="Details"
  >
    <button v-if="waits || old" type="button" class="btn quiet" :class="{ lead: !old }" @click="repairing = true">Fix it</button>
    <template #below>
      <div class="error-row">
        <p>{{ often }}</p>
        <p v-if="note.fault.at.length"><code v-for="place in note.fault.at" :key="place">{{ place }}</code></p>
        <p v-if="note.since && note.repair">It came {{ originOf(note) }}.</p>
        <p v-if="note.tasks.length">
          {{ note.likely ? 'Written in' : 'The release has' }}
          <template v-for="(task, i) in note.tasks" :key="task.id">{{ i ? ', ' : '' }}<RouterLink :to="taskLink(task.id)">{{ task.title }}</RouterLink></template>
        </p>
        <p v-if="note.repair">Repaired in <RouterLink :to="taskLink(note.repair.task.id)">{{ note.repair.task.title }}</RouterLink></p>
        <div class="error-row__actions">
          <a v-if="note.fault.url" class="btn quiet" :href="note.fault.url" target="_blank" rel="noopener">Open its page</a>
          <TakeBackButton v-if="culprit" :id="culprit.id" @done="$emit('changed')" />
          <button v-if="waits" type="button" class="btn quiet" title="Until it happens in a newer release" :disabled="puttingAside.busy()" @click="puttingAside.run()">Not now</button>
        </div>
      </div>
    </template>
  </ShippingRow>
  <RepairDialog v-if="repairing" :note="note" @close="repairing = false" @added="repairing = false; $emit('changed')" />
</template>

<style scoped>
.error-row {
  color: var(--ink-2);
  font-size: var(--fs-sm);
  line-height: 1.6;
}
.error-row p {
  margin: 0;
}
.error-row a:not(.btn) {
  color: var(--ink);
}
.error-row code {
  display: block;
  overflow-wrap: anywhere;
}
.error-row__actions {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin: 4px 0 0 -8px;
}
</style>
