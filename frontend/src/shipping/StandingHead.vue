<script setup lang="ts">
// How a repository stands, as a number that is read from afar: the commits that no release
// has yet. Below it is whether the branch passes its checks, and when the last release was.
import { computed } from 'vue';
import { ago, count, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { answerOf, whyNot } from './answer';
import { branchFact, GLYPH_OF, type Repository } from './facts';

const props = defineProps<{ repository: Repository }>();
const now = useNow();
const answer = computed(() => answerOf(props.repository));
const branch = computed(() => branchFact(props.repository));
const newest = computed(() => props.repository.releases[0]);
const why = computed(() => whyNot(props.repository));
</script>

<template>
  <h1 class="standing" :class="{ 'standing--done': answer.done }">
    <StateGlyph v-if="answer.done" glyph="done" label="" :size="30" />
    <span v-if="answer.figure !== undefined" class="standing__figure">{{ count(answer.figure) }}</span>
    <span class="standing__text">{{ answer.text }}<template v-if="answer.tag">{{ ' ' }}<span class="standing__tag"><AppIcon name="tag" :size="15" />{{ answer.tag }}</span></template></span>
  </h1>
  <p v-if="branch || newest || why" class="standing__facts">
    <span v-if="branch"><StateGlyph :glyph="GLYPH_OF[branch.dot]" label="" :size="14" />{{ branch.text }}</span>
    <span v-if="newest" :title="dateTime(newest.at, now)"><template v-if="answer.done">{{ newest.tag }}, </template><template v-else>Released </template>{{ ago(newest.at, now) }}</span>
    <span v-if="why">{{ why }}</span>
  </p>
</template>

<style scoped>
.standing {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  gap: 0 10px;
  margin: 0;
  font-size: var(--fs-xl);
  font-weight: var(--fw-medium);
  line-height: 1.2;
}
.standing--done {
  align-items: center;
}
.standing__figure {
  font-size: 44px;
  font-weight: var(--fw-strong);
  font-variant-numeric: tabular-nums;
  letter-spacing: var(--ls-title);
  line-height: 1;
}
.standing__tag {
  white-space: nowrap;
}
.standing__tag > svg {
  display: inline;
  margin: 0 4px 0 2px;
  color: var(--hue-1);
  vertical-align: -2px;
}
.standing__facts {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 16px;
  min-height: 20px;
  margin: 8px 0 0;
  color: var(--ink-3);
  font-size: var(--fs-base);
}
.standing__facts > span {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
</style>
