<script setup lang="ts">
// Who has reviewed and voted how, and the way to have it done again.
import { computed } from 'vue';
import type { HookOutcome, ReviewVote } from '../../api/types.gen';
import { HOOK_OUTCOME, type Glyph } from '../../lib/labels';
import LogoMark from '../../ui/LogoMark.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import RunAgain from './RunAgain.vue';
import { useReviewerMark } from './verdicts';

const props = defineProps<{ votes: ReviewVote[]; /** Runs the review again, where that is possible now. */ again?: () => Promise<unknown> }>();

const GLYPH: Record<HookOutcome, Glyph> = { passed: 'done', failed: 'failed', impossible: 'wait', stopped: 'cancelled' };
const markOf = useReviewerMark();
const all = computed(() => props.votes.map(({ model = '', outcome }) => ({ ...markOf(model), outcome })));
</script>

<template>
  <div class="votes">
    <ul v-if="all.length" class="votes__who" aria-label="Reviewers">
      <li v-for="(v, i) in all" :key="i">
        <LogoMark :name="v.logo" plain :size="14" /> {{ v.name }}
        <StateGlyph v-if="all.length > 1" :glyph="GLYPH[v.outcome]" :label="HOOK_OUTCOME[v.outcome]" :size="13" />
      </li>
    </ul>
    <RunAgain v-if="again" :class="all.length ? 'at-end' : 'at-edge'" :again="again" />
  </div>
</template>

<style scoped>
.votes {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-top: 8px;
}
.votes__who {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 16px;
  min-width: 0;
  margin: 0;
  padding: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  list-style: none;
}
.votes__who > li {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}
</style>
