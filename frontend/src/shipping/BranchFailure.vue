<script setup lang="ts">
// A branch that fails its checks: since when, whose work can be the reason, and
// what the checks say.
import { computed, ref } from 'vue';
import type { Full } from '../api/types';
import type { ShippingFailure } from '../api/types.gen';
import { dateTime, time } from '../lib/format';
import { taskLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import AgentButton from './AgentButton.vue';
import CommitChecks from './CommitChecks.vue';
import TakeBackButton from './TakeBackButton.vue';

const props = defineProps<{ branch: string; folder: string; failure: Full<ShippingFailure> }>();
defineEmits<{ changed: [] }>();
const open = ref(false);
const now = useNow();
const DAY = 24 * 60 * 60 * 1000;
// Within a day the hour says enough.
const since = computed(() => (now.value - Date.parse(props.failure.since) < DAY ? time(props.failure.since) : dateTime(props.failure.since, now.value)));
</script>

<template>
  <section class="failure" :aria-label="`${branch} fails`">
    <div class="failure__text">
      <h3 class="failure__title">{{ branch }} fails since {{ since }}</h3>
      <p class="failure__why">
        <code>{{ failure.commit.slice(0, 8) }}</code> {{ failure.subject }}
        <template v-if="failure.tasks.length">
          · from
          <template v-for="(task, i) in failure.tasks" :key="task.id">{{ i ? ', ' : '' }}<RouterLink :to="taskLink(task.id)">{{ task.title }}</RouterLink></template>
          <template v-if="failure.others"> or a commit without a task</template>
        </template>
      </p>
      <p v-if="failure.repair" class="failure__why">It is repaired in <RouterLink :to="taskLink(failure.repair.id)">{{ failure.repair.title }}</RouterLink></p>
    </div>
    <div class="failure__actions">
      <button type="button" class="btn quiet" :aria-expanded="open" @click="open = !open">Checks</button>
      <TakeBackButton v-if="!failure.repair && failure.tasks.length === 1 && !failure.others" :id="failure.tasks[0]!.id" @done="$emit('changed')" />
      <AgentButton v-if="!failure.repair" to="repair" class="sm" :of="{ folder }" @told="$emit('changed')">Fix it</AgentButton>
    </div>
    <div v-if="open" class="failure__checks"><CommitChecks :folder="folder" :commit="failure.commit" @changed="$emit('changed')" /></div>
  </section>
</template>

<style scoped>
.failure {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  margin-bottom: 14px;
  padding: 11px 12px 11px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
}
.failure__text {
  flex: 1 1 260px;
  min-width: 0;
}
.failure__title {
  margin: 0;
  color: var(--err-ink);
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
}
.failure__why {
  margin: 3px 0 0;
  color: var(--ink-2);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.failure__why a {
  color: var(--ink);
}
.failure__actions {
  display: flex;
  gap: 6px;
}
/* Below the text, "Checks" begins where the text does. */
@media (max-width: 600px) {
  .failure__actions {
    margin-left: -8px;
  }
}
.failure__checks {
  flex: 1 1 100%;
  min-width: 0;
}
</style>
