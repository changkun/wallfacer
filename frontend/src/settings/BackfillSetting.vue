<script setup lang="ts">
// Writes what older tasks lack, for as many tasks as chosen. The server puts
// them in a queue and answers how many.
import { ref } from 'vue';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import { count, plural } from '../lib/format';

const props = defineProps<{
  label: string;
  help: string;
  /** Has the server write it for so many tasks, or for all with 0. Says for how many it does, and how many lack it. */
  write: (limit: number) => Promise<{ queued: number; lacking: number }>;
  /** What is written, as in "Titles". */
  many: string;
  /** What to say when no task lacks it. */
  none: string;
}>();

const LIMITS = [
  ...[5, 10, 25, 50].map((n) => ({ value: n, label: plural(n, 'task') })),
  { value: 0, label: 'All tasks' },
];
const limit = ref(10);

const writing = useAction(() => props.write(limit.value), {
  failed: `${props.many} were not written.`,
  done: ({ queued, lacking }) => {
    if (!queued) return props.none;
    return `${props.many} are being written for ${lacking > queued ? `${count(queued)} of ` : ''}${plural(Math.max(lacking, queued), 'task')}.`;
  },
});
</script>

<template>
  <div class="row">
    <span class="row-main">
      <span class="row-title">{{ label }}</span>
      <span class="row-help">{{ help }}</span>
    </span>
    <span class="row-end">
      <AppSelect v-model="limit" :options="LIMITS" :aria-label="`${label}: for how many tasks`" small />
      <button type="button" class="btn quiet" :aria-label="label" :disabled="writing.busy()" @click="writing.run()">Write</button>
    </span>
  </div>
</template>
