<script setup lang="ts">
// Who wrote something, and when. What else there is to know of it follows.
import { computed } from 'vue';
import { ago, dateTime } from '../lib/format';
import { useNow } from '../lib/useNow';

const props = defineProps<{ who: string; at: string; /** Its page on GitHub. */ to?: string }>();
const now = useNow();
const when = computed(() => ago(props.at, now.value));
const whenThere = computed(() => [when.value, 'GitHub'].join(' · '));
</script>

<template>
  <p class="said-head">
    <span class="said-head__who">{{ who }}</span>
    <a v-if="to" class="reach said-head__at" :href="to" target="_blank" rel="noopener" :title="dateTime(at, now)">{{ whenThere }}</a>
    <time v-else class="said-head__at" :datetime="at" :title="dateTime(at, now)">{{ when }}</time>
    <slot />
  </p>
</template>

<style scoped>
.said-head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 24px;
  margin: 0;
}
.said-head__who {
  font-weight: var(--fw-medium);
}
.said-head__at {
  font-size: var(--fs-sm);
  color: var(--ink-3);
  text-decoration: none;
}
a.said-head__at:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
</style>
