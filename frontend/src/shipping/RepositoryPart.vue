<script setup lang="ts">
// One repository of several: how it stands, and what of it users do not have yet.
import { computed } from 'vue';
import { useNow } from '../lib/useNow';
import { answerOf } from './answer';
import { branchFact, type Repository } from './facts';
import ReleaseButton from './ReleaseButton.vue';
import StateDot from './StateDot.vue';
import UnreleasedTab from './UnreleasedTab.vue';

const props = defineProps<{ repository: Repository }>();
defineEmits<{ release: [] }>();
const now = useNow();
const state = computed(() => branchFact(props.repository));
const answer = computed(() => answerOf(props.repository, now.value));
</script>

<template>
  <section class="repository" :aria-label="repository.name">
    <header class="repository__head">
      <div class="repository__text">
        <h2><StateDot v-if="state" :dot="state.dot" :label="state.text" /> {{ repository.name }}</h2>
        <p>{{ answer.title }}. {{ answer.about }}</p>
      </div>
      <a v-if="repository.url" class="btn quiet" :href="repository.url" target="_blank" rel="noopener">Open on GitHub</a>
      <ReleaseButton :repository="repository" @release="$emit('release')" />
    </header>
    <UnreleasedTab :repository="repository" />
  </section>
</template>

<style scoped>
.repository {
  margin-top: 28px;
}
.repository__head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 8px;
  padding: 0 0 8px 10px;
  border-bottom: 1px solid var(--rule);
}
.repository__text {
  flex: 1 1 280px;
  min-width: 0;
}
h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: var(--fs-md);
  font-weight: var(--fw-medium);
}
p {
  margin: 2px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
/* The rows belong to the repository above them. */
.repository :deep(.ship-section) {
  margin-top: 10px;
}
</style>
