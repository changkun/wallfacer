<script setup lang="ts">
// A task or a spec that came of the note, and how far it is.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { api } from '../api/client';
import type { Full } from '../api/types';
import type { TaskShipping } from '../api/types.gen';
import { TASK_STATUS } from '../lib/labels';
import { specLink, taskLink } from '../lib/links';
import { statusOf } from '../plan/specStatus';
import { inWorkspace } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useTaskStore } from '../stores/tasks';
import { taskName } from '../task/dependencies';
import { useWhileSeen } from '../shipping/whileSeen';
import { useResource } from '../ui/resource';
import { farOf } from './facts';
import type { Proposal } from './server';

const props = defineProps<{ proposal: Proposal }>();
const tasks = useTaskStore();
const specs = useSpecStore();
if (props.proposal.spec && !specs.loaded) void specs.fetchTree();

const EVERY_MS = 30_000;
const task = computed(() => (props.proposal.task ? tasks.find(props.proposal.task) : undefined));
const shipping = useResource<Full<TaskShipping>>(async (signal) => {
  if (!task.value?.branch_name) return { ways: [] };
  return api('GET', inWorkspace(`/tasks/${task.value.id}/shipping`), undefined, signal);
}, { reloadOn: [() => task.value?.branch_name, () => task.value?.status] });
useWhileSeen(() => { if (shipping.data.value?.ways.length) void shipping.reload(); }, EVERY_MS);

const item = computed(() => {
  const spec = props.proposal.spec;
  if (!spec) {
    const now = task.value;
    return { to: taskLink(props.proposal.task!), name: now ? taskName(now) : props.proposal.title, state: now && TASK_STATUS[now.status] };
  }
  const now = specs.find(spec.id, spec.folder);
  return { to: specLink(spec.id, spec.folder), name: now?.spec.title || spec.title || spec.id, state: now && statusOf(now) };
});
const far = computed(() => farOf(shipping.data.value?.ways ?? []));
</script>

<template>
  <p class="became">
    <RouterLink class="link" :to="item.to">{{ item.name }}</RouterLink>
    <span v-if="item.state" class="became__state" :data-tone="item.state.tone">{{ far && task?.status === 'done' ? far : [item.state.label, far].filter(Boolean).join(', ') }}</span>
    <span v-if="shipping.error.value" class="became__state">How far it is could not be loaded.</span>
  </p>
</template>

<style scoped>
.became {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0 10px;
  margin: 0;
  padding: 3px 0;
}
.became > :first-child {
  flex: 1;
  min-width: 120px;
  overflow-wrap: anywhere;
}
.became__state {
  flex: none;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.became__state[data-tone="ok"] { color: var(--ok-ink); }
.became__state[data-tone="warn"] { color: var(--warn-ink); }
.became__state[data-tone="err"] { color: var(--err-ink); }
</style>
