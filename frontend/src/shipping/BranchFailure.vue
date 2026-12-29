<script setup lang="ts">
// A branch that fails its checks: since when, whose work can be the reason, and
// what the checks say.
import { computed, ref } from 'vue';
import type { ShippingFailure } from '../api/types.gen';
import { dateTime, time } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import AgentButton from './AgentButton.vue';
import CommitChecks from './CommitChecks.vue';
import BrokenRow from './BrokenRow.vue';
import TakeBackButton from './TakeBackButton.vue';

const props = defineProps<{ branch: string; folder: string; failure: ShippingFailure }>();
defineEmits<{ changed: [] }>();
const open = ref(false);
const now = useNow();
const DAY = 24 * 60 * 60 * 1000;
// Within a day the hour says enough.
const since = computed(() => (now.value - Date.parse(props.failure.since) < DAY ? time(props.failure.since) : dateTime(props.failure.since, now.value)));
</script>

<template>
  <BrokenRow :title="`${branch} has been failing since ${since}`" :label="`${branch} is failing`">
    <p>
      <code>{{ failure.commit.slice(0, 8) }}</code> {{ failure.subject }}
      <template v-if="failure.tasks.length">
        · from
        <template v-for="(task, i) in failure.tasks" :key="task.id">{{ i ? ', ' : '' }}<RouterLink :to="taskLink(task.id)">{{ task.title }}</RouterLink></template>
        <template v-if="failure.others"> or a commit without a task</template>
      </template>
    </p>
    <p v-if="failure.repair">Fix: <RouterLink :to="taskLink(failure.repair.id)">{{ failure.repair.title }}</RouterLink></p>
    <template #actions>
      <button type="button" class="btn quiet" :aria-expanded="open" @click="open = !open">Checks</button>
      <TakeBackButton v-if="!failure.repair && failure.tasks.length === 1 && !failure.others" :id="failure.tasks[0]!.id" @done="$emit('changed')" />
      <AgentButton v-if="!failure.repair" to="repair" class="quiet lead" :of="{ folder }" @told="$emit('changed')">Fix it</AgentButton>
    </template>
    <template v-if="open" #below><CommitChecks :folder="folder" :commit="failure.commit" @changed="$emit('changed')" /></template>
  </BrokenRow>
</template>
