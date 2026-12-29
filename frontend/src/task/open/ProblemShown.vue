<script setup lang="ts">
// The rest of a problem that a review has found, and who has reviewed.
import type { ReviewVote } from '../../api/types.gen';
import ReviewVotes from './ReviewVotes.vue';

defineProps<{ note?: string; place?: string; votes: ReviewVote[]; again?: () => Promise<unknown> }>();
</script>

<template>
  <p v-if="note" class="problem__note">{{ note }}</p>
  <code v-if="place" class="problem__place">{{ place }}</code>
  <ReviewVotes :votes="votes" :again="again" />
</template>

<style scoped>
.problem__note {
  margin: 0 0 6px;
  overflow-wrap: anywhere;
}
.problem__place {
  color: var(--ink-3);
  overflow-wrap: anywhere;
}
</style>
