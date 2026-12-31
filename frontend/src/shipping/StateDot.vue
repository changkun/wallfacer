<script setup lang="ts">
// The state of something in one color. Its words are beside it, or in the label
// for those who do not see the color.
import type { Dot } from './facts';

defineProps<{ dot: Dot; label?: string }>();
</script>

<template>
  <span class="state-dot" :class="`state-dot--${dot}`" :role="label ? 'img' : undefined" :aria-label="label" :title="label" :aria-hidden="!label" />
</template>

<style scoped>
.state-dot {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: 50%;
}
.state-dot--ok {
  background: var(--ok);
}
.state-dot--merged {
  background: var(--purple);
}
.state-dot--err {
  background: var(--err);
}
.state-dot--warn {
  background: var(--warn);
}
.state-dot--run {
  background: var(--run);
  animation: pulse 1.6s ease-in-out infinite;
}
.state-dot--none {
  box-shadow: inset 0 0 0 1.5px var(--ink-4);
}
</style>
