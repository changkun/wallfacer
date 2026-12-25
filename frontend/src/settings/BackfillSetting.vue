<script setup lang="ts">
// Writes what older tasks lack, for as many tasks as chosen. The server puts
// them in a queue and answers how many.
import { ref } from 'vue';
import { api } from '../api/client';
import { useAction } from '../ui/action';
import AppSelect from '../ui/AppSelect.vue';
import { count, plural } from '../lib/format';

const props = defineProps<{
  label: string;
  help: string;
  path: string;
  /** The field of the answer that counts the tasks that lack it. */
  total: string;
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

const writing = useAction(() => api<{ queued: number } & Record<string, number>>('POST', props.path, { limit: limit.value }), {
  failed: `${props.many} were not written.`,
  done: ({ queued, [props.total]: total }) => {
    if (!queued) return props.none;
    return `${props.many} are being written for ${total > queued ? `${count(queued)} of ` : ''}${plural(Math.max(total, queued), 'task')}.`;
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
      <button type="button" class="btn sm ghost" :aria-label="label" :disabled="writing.busy()" @click="writing.run()">Write</button>
    </span>
  </div>
</template>
