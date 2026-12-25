<script setup lang="ts">
// The portrait of a person, or their first letter. It is decoration: the name
// stands beside it.
withDefaults(defineProps<{
  name: string;
  /** Address of the portrait. */
  picture?: string;
  /** Letters to show without one, in place of the first. */
  initials?: string;
  size?: number;
}>(), { size: 20 });
</script>

<template>
  <span class="person" :style="{ width: `${size}px`, height: `${size}px` }" aria-hidden="true">
    <img v-if="picture" :src="picture" alt="" referrerpolicy="no-referrer">
    <template v-else>{{ initials || name.slice(0, 1).toUpperCase() }}</template>
  </span>
</template>

<style scoped>
.person {
  display: grid;
  place-items: center;
  flex: none;
  overflow: hidden;
  border-radius: 50%;
  background: var(--ink);
  color: var(--bg);
  font-size: var(--fs-9);
  font-weight: var(--fw-medium);
}
img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
