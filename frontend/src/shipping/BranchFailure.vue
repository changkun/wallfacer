<script setup lang="ts">
// A branch that fails its checks: since when, whose work can be the reason, and
// what the checks say.
import { computed } from 'vue';
import type { ShippingFailure } from '../api/types.gen';
import { sinceTime } from '../lib/format';
import { commitLink, taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import AgentButton from './AgentButton.vue';
import CommitChecks from './CommitChecks.vue';
import ShippingRow from './ShippingRow.vue';
import TakeBackButton from './TakeBackButton.vue';

const props = defineProps<{ branch: string; folder: string; failure: ShippingFailure }>();
defineEmits<{ changed: [] }>();
const now = useNow();
const fact = computed(() => {
  const { repair, since, tasks, subject } = props.failure;
  if (repair) return `Being fixed in “${repair.title}”`;
  return `Since ${sinceTime(since, now.value)}, ${tasks.map((t) => t.title).join(', ') || subject}`;
});
</script>

<template>
  <ShippingRow :dot="failure.repair ? 'run' : 'err'" :name="`${branch} is failing`" :fact="fact" more="Checks">
    <AgentButton v-if="!failure.repair" to="repair" class="quiet lead" :of="{ folder }" @told="$emit('changed')">Fix</AgentButton>
    <template #below>
      <p v-if="failure.repair">Fix: <RouterLink :to="taskLink(failure.repair.id)">{{ failure.repair.title }}</RouterLink></p>
      <p>Commit: <RouterLink :to="commitLink(folder, failure.commit)">{{ failure.subject }}</RouterLink></p>
      <p v-if="failure.tasks.length">
        From
        <template v-for="(task, i) in failure.tasks" :key="task.id">{{ i ? ', ' : '' }}<RouterLink :to="taskLink(task.id)">{{ task.title }}</RouterLink></template>
        <template v-if="failure.others"> or a commit without a task</template>
      </p>
      <CommitChecks :folder="folder" :commit="failure.commit" @changed="$emit('changed')" />
    </template>
    <template v-if="!failure.repair && failure.tasks.length === 1 && !failure.others" #acts>
      <TakeBackButton :id="failure.tasks[0]!.id" @done="$emit('changed')" />
    </template>
  </ShippingRow>
</template>
