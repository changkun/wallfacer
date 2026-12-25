<script setup lang="ts" generic="T">
// What a page or a panel shows for something it loads: the content, or that it
// is loading, that loading failed, or that there is nothing. A failed load is
// never drawn as an empty list, and content that is there stays while it is
// loaded again.
import AppIcon from './AppIcon.vue';
import type { Resource } from './resource';

defineProps<{
  of: Resource<T>;
  /** What could not be loaded, as in "The routines could not be loaded." */
  failed: string;
  /** Whether the loaded value holds nothing to show; then the slot "empty" is used. */
  isEmpty?: (value: T) => boolean;
}>();
</script>

<template>
  <div v-if="of.error.value" class="load-error" role="alert">
    <AppIcon name="alert" />
    <span class="load-error__text">{{ failed }} {{ of.error.value }}</span>
    <button type="button" class="btn ghost sm" :disabled="of.loading.value" @click="of.reload()">Try again</button>
  </div>
  <template v-if="of.data.value !== undefined">
    <slot v-if="isEmpty?.(of.data.value as T)" name="empty" />
    <slot v-else :value="(of.data.value as T)" />
  </template>
  <p v-else-if="of.loading.value" class="load-wait" role="status"><AppIcon name="spinner" /> Loading…</p>
</template>

<style scoped>
.load-error {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 14px;
  border: 1px solid color-mix(in srgb, var(--err) 35%, transparent);
  border-radius: var(--r-lg);
  background: var(--tint-red);
  font-size: var(--fs-base);
}
.load-error > svg {
  color: var(--err-ink);
}
.load-error__text {
  flex: 1;
  min-width: 0;
}
.load-wait {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  padding: 14px 0;
  font-size: var(--fs-base);
  color: var(--ink-3);
}
</style>
