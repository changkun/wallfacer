<script setup lang="ts">
// A branch that fails its checks: since when, whose work can be the reason, and
// what the checks say.
import { computed } from 'vue';
import type { ShippingFailure } from '../api/types.gen';
import { t } from '../i18n';
import { sinceTime } from '../lib/format';
import { commitLink, taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import AgentButton from './AgentButton.vue';
import CommitChecks from './CommitChecks.vue';
import ShippingRow from './ShippingRow.vue';
import TakeBackButton from './TakeBackButton.vue';
import TaskLinks from './TaskLinks.vue';

const props = defineProps<{ branch: string; folder: string; failure: ShippingFailure }>();
defineEmits<{ changed: [] }>();
const now = useNow();
const fact = computed(() => {
  const { repair, since, tasks, subject } = props.failure;
  if (repair) return t('Being fixed in “{0}”', repair.title);
  return t('Since {0}, {1}', sinceTime(since, now.value), tasks.map((task) => task.title).join(t(', ')) || subject);
});
/** The only task that can have caused it. */
const cause = computed(() => (props.failure.tasks.length === 1 && !props.failure.others ? props.failure.tasks[0] : undefined));
</script>

<template>
  <ShippingRow :dot="failure.repair ? 'run' : 'err'" :name="t('{0} is failing', branch)" :fact="fact" opens="checks">
    <AgentButton v-if="!failure.repair" to="repair" class="quiet lead" :of="{ folder }" v-bind="cause && { title: t('Sends the failed checks to the agent of “{0}”', cause.title) }" @told="$emit('changed')">Fix</AgentButton>
    <template #below>
      <p v-if="failure.repair">Fix: <RouterLink :to="taskLink(failure.repair.id)">{{ failure.repair.title }}</RouterLink></p>
      <p>Commit: <RouterLink :to="commitLink(folder, failure.commit)">{{ failure.subject }}</RouterLink></p>
      <p v-if="failure.tasks.length && failure.others">
        From <TaskLinks :tasks="failure.tasks" /> or a commit without a task
      </p>
      <p v-else-if="failure.tasks.length">
        From <TaskLinks :tasks="failure.tasks" />
      </p>
      <CommitChecks :folder="folder" :commit="failure.commit" @changed="$emit('changed')" />
    </template>
    <template v-if="!failure.repair && cause" #acts>
      <TakeBackButton :id="cause.id" @done="$emit('changed')" />
    </template>
  </ShippingRow>
</template>
