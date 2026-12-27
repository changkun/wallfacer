<script setup lang="ts" generic="T">
// What a page or a panel shows for something it loads: the content, or that it
// is loading, that loading failed, or that there is nothing. A failed load is
// never drawn as an empty list, and content that is there stays while it is
// loaded again. While the server is away, the bar over the page gives the
// reason once, and what is missing is loaded without a press when it is back.
import { useConnection } from '../lib/connection';
import LoadingLines from './LoadingLines.vue';
import type { Resource } from './resource';

withDefaults(defineProps<{
  of: Resource<T>;
  /** What could not be loaded, as in "The routines could not be loaded." */
  failed: string;
  /** Whether the loaded value holds nothing to show; then the slot "empty" is used. */
  isEmpty?: (value: T) => boolean;
  /** For how many lines there is room until it is here. */
  lines?: number;
}>(), { isEmpty: undefined, lines: 4 });
const connection = useConnection();
</script>

<template>
  <div v-if="of.error.value && !connection.offline" class="load-error" role="alert">
    <span class="load-error__text">{{ failed }} {{ of.error.value }}</span>
    <button type="button" class="btn quiet" :disabled="of.loading.value" @click="of.reload()">Try again</button>
  </div>
  <template v-if="of.data.value !== undefined">
    <slot v-if="isEmpty?.(of.data.value as T)" name="empty" />
    <slot v-else :value="(of.data.value as T)" />
  </template>
  <p v-else-if="of.error.value && connection.offline" class="load-wait">{{ failed }}</p>
  <LoadingLines v-else-if="of.loading.value" :lines="lines" />
</template>

<style scoped>
.load-error {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  padding: 8px 8px 8px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-red);
  font-size: var(--fs-base);
  line-height: 1.5;
}
/* In a narrow list the button goes under the text. */
.load-error__text {
  flex: 1 1 200px;
  min-width: 0;
}
.load-wait {
  margin: 0;
  padding: 14px 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
</style>
