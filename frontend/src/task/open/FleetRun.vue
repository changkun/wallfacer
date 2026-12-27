<script setup lang="ts">
// A run in which agents hand work to each other: who took part, and what they
// said and did, in the order it happened.
import { computed, ref } from 'vue';
import { api, ApiError } from '../../api/client';
import type { Task, TaskEvent, TaskTrace } from '../../api/types';
import { plural, time } from '../../lib/format';
import MarkdownText from '../../ui/MarkdownText.vue';
import { useResource } from '../../ui/resource';
import { membersOf, messagesOf } from './graph';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';
import { inWorkspace } from '../../stores/openWorkspace';

const props = defineProps<{ task: Task; events: TaskEvent[] }>();

const trace = useResource(async (signal) => {
  try {
    return await api<TaskTrace>('GET', inWorkspace(`/tasks/${props.task.id}/trace`), undefined, signal);
  } catch (e) {
    // There is none before the run is over.
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}, { reloadOn: [() => props.task.updated_at] });

const messages = computed(() => messagesOf(props.events));
const members = computed(() => membersOf(trace.data.value ?? null, messages.value, isWorking(props.task)));
const MOST = 100;
const all = ref(false);
const shown = computed(() => (all.value ? messages.value : messages.value.slice(-MOST)));
</script>

<template>
  <OpenSection v-if="members.length" title="Agents of the fleet">
    <ul class="card fleet-run__members">
      <li v-for="m in members" :key="m.id">
        <span class="fleet-run__name">{{ m.name }}</span>
        <span v-if="m.from.length" class="fleet-run__quiet">got work from {{ m.from.join(', ') }}</span>
        <span class="state" :class="`state-${m.tone}`">{{ m.state }}</span>
      </li>
    </ul>
    <button v-if="shown.length < messages.length" type="button" class="btn quiet fleet-run__earlier" @click="all = true">
      Show {{ plural(messages.length - shown.length, 'earlier message') }}
    </button>
    <ol v-if="shown.length" class="fleet-run__messages">
      <li v-for="m in shown" :key="m.id">
        <div class="fleet-run__who"><strong>{{ m.who }}</strong> <time>{{ time(m.at, true) }}</time></div>
        <MarkdownText v-if="m.kind === 'said'" :text="m.text" />
        <p v-else class="fleet-run__quiet">{{ m.kind === 'handed' ? 'was given work' : `used ${m.text}` }}</p>
      </li>
    </ol>
  </OpenSection>
</template>

<style scoped>
.fleet-run__members,
.fleet-run__messages {
  margin: 0;
  padding: 0;
  list-style: none;
}
.fleet-run__members > li {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 14px;
}
.fleet-run__members > li + li {
  border-top: 1px solid var(--rule);
}
.fleet-run__members .state {
  margin-left: auto;
}
.fleet-run__name {
  font-weight: var(--fw-medium);
}
.fleet-run__quiet {
  margin: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.fleet-run__earlier {
  align-self: center;
}
.fleet-run__messages {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.fleet-run__who {
  margin-bottom: 2px;
  font-size: var(--fs-sm);
}
.fleet-run__who > time {
  margin-left: 6px;
  color: var(--ink-3);
  font-variant-numeric: tabular-nums;
}
.fleet-run__messages :deep(.prose-content) {
  font-size: var(--fs-base);
}
</style>
