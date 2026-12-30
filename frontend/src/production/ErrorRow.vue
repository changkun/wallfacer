<script setup lang="ts">
// One error of production: how often it happens, where it comes from, and what can be done.
// What is below the line says all of it, with links, so the line has only the name meanwhile.
import { computed, ref } from 'vue';
import { t, tn } from '../i18n';
import { ago, capital, count, dateTime } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import ShippingRow from '../shipping/ShippingRow.vue';
import TaskLinks from '../shipping/TaskLinks.vue';
import TakeBackButton from '../shipping/TakeBackButton.vue';
import { call } from '../stores/call';
import { useAction } from '../ui/action';
import RepairDialog from './RepairDialog.vue';
import { cameWith, culpritOf, errorFact, titleOf, type ErrorNote } from './production';

const props = defineProps<{ note: ErrorNote; /** It is among those that nobody has to look at. */ old?: boolean }>();
const emit = defineEmits<{ changed: [] }>();
const now = useNow();
const repairing = ref(false);
const open = ref(false);

const fact = computed(() => (props.old && !props.note.aside ? { dot: 'none' as const, text: t('Older error') } : errorFact(props.note, now.value)));
const line = computed(() => (open.value ? '' : [props.note.fault.count && `${count(props.note.fault.count)}×`, fact.value.text].filter(Boolean).join(' · ')));
const howOften = computed(() => {
  const { count: times, people } = props.note.fault;
  if (!people) return times ? tn(times, '{0} time', '{0} times') : '';
  if (people === 1) return times ? tn(times, '{0} time for one person', '{0} times for one person') : t('for one person');
  return times ? tn(times, '{0} time for {1} people', '{0} times for {1} people', count(people)) : t('for {0} people', count(people));
});
const often = computed(() => {
  const { first, last } = props.note.fault;
  return [howOften.value, t('first {0}', ago(first, now.value)), t('last {0}', ago(last, now.value))].filter(Boolean).join(t(', ', { as: 'facts' }));
});
const culprit = computed(() => culpritOf(props.note));

const puttingAside = useAction(async () => {
  const { source, fault } = props.note;
  await call('POST /production/sources/{source}/errors/{error}/aside', { source, error: fault.id });
  emit('changed');
}, { failed: t('The error was not ignored.') });
</script>

<template>
  <ShippingRow v-model:open="open" :dot="fact.dot" :name="titleOf(note.fault)" :fact="line" :hint="dateTime(note.fault.last, now)" opens="details">
    <button v-if="note.waits || old" type="button" class="btn quiet lead" title="Opens a new task for it" @click="repairing = true">Fix</button>
    <template #below>
      <p>{{ often }}</p>
      <p v-if="note.fault.at.length"><code v-for="place in note.fault.at" :key="place" class="place">{{ place }}</code></p>
      <p v-if="note.repair?.stage === 'in_work'">
        Being fixed in <RouterLink :to="taskLink(note.repair.task.id)">{{ note.repair.task.title }}</RouterLink>
      </p>
      <p v-else-if="note.repair">
        {{ t('{0}: {1}', fact.text, '') }}<RouterLink :to="taskLink(note.repair.task.id)">{{ note.repair.task.title }}</RouterLink>
      </p>
      <template v-if="note.since">
        <p v-if="!note.since.tag && note.since.landing === note.tasks[0]?.title">
          Since <TaskLinks :tasks="note.tasks" />
        </p>
        <p v-else-if="!note.tasks.length">{{ capital(cameWith(note.since)) }}</p>
        <p v-else-if="note.likely">
          {{ capital(cameWith(note.since)) }}, probably caused by <TaskLinks :tasks="note.tasks" />
        </p>
        <p v-else>
          {{ capital(cameWith(note.since)) }}, with <TaskLinks :tasks="note.tasks" />
        </p>
      </template>
    </template>
    <template #acts>
      <a v-if="note.fault.url" class="btn quiet" :href="note.fault.url" target="_blank" rel="noopener" aria-label="Open error">Open</a>
      <TakeBackButton v-if="culprit" :id="culprit.id" @done="$emit('changed')" />
      <button v-if="note.waits" type="button" class="btn quiet" title="Ignore until it happens in a newer release" :disabled="puttingAside.busy()" @click="puttingAside.run()">Ignore</button>
    </template>
  </ShippingRow>
  <RepairDialog v-if="repairing" :note="note" @close="repairing = false" @added="repairing = false; $emit('changed')" />
</template>

<style scoped>
.place {
  display: block;
}
</style>
