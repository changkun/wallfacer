<script setup lang="ts">
// One change of the record: what it is, who accepted it and since which release
// users have it. Below it is what the record says about each of its tasks.
import { computed } from 'vue';
import type { ShippingTask } from '../api/types.gen';
import { ago, dateTime, plural } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { changeFact, entryLines, type Change } from './record';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ change: Change; /** Those that can be opened here. */ tasks: ShippingTask[]; /** The page of the repository on the host, or ''. */ url: string }>();

const now = useNow();
const fact = computed(() => changeFact(props.change));
const taskOf = (id: string) => props.tasks.find((t) => t.id.startsWith(id));
const only = computed(() => (props.change.entries.length === 1 ? taskOf(props.change.entries[0].task) : undefined));
const page = (path: string) => (props.url ? `${props.url}/${path}` : undefined);
</script>

<template>
  <ShippingRow
    :dot="fact.dot" :name="change.title" :to="only && taskLink(only.id)" :href="page(`commit/${change.commit}`)"
    :mark="change.pull ? `#${change.pull}` : change.commit.slice(0, 8)" :mark-href="change.pull ? page(`pull/${change.pull}`) : undefined"
    :fact="fact.text" more="Record" :hint="dateTime(change.at, now)"
  >
    <span class="record-row__when" :title="dateTime(change.at, now)">{{ change.release || 'Not released' }} · {{ ago(change.at, now) }}</span>
    <template #below>
      <dl v-for="entry in change.entries" :key="entry.task" class="record-row__entry">
        <dt>Task</dt>
        <dd>
          <RouterLink v-if="taskOf(entry.task)" :to="taskLink(taskOf(entry.task)!.id)">{{ entry.title }}</RouterLink>
          <template v-else>{{ entry.title }}</template>
        </dd>
        <template v-for="line in entryLines(entry)" :key="line.name + line.text">
          <dt>{{ line.name }}</dt>
          <dd>{{ line.text }}</dd>
        </template>
      </dl>
      <p class="record-row__commit">{{ plural(change.commits, 'commit') }} by {{ change.author }}, the last is <code>{{ change.commit.slice(0, 12) }}</code></p>
    </template>
  </ShippingRow>
</template>

<style scoped>
.record-row__when {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.record-row__entry {
  display: grid;
  grid-template-columns: 88px minmax(0, 1fr);
  gap: 3px 10px;
  margin: 0 0 8px;
}
.record-row__entry dt {
  color: var(--ink-3);
}
.record-row__entry dd {
  margin: 0;
  color: var(--ink-2);
  overflow-wrap: anywhere;
}
.record-row__entry a {
  color: var(--ink);
}
.record-row__commit {
  margin: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
</style>
