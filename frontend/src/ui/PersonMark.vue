<script setup lang="ts">
// The portrait of a person, or their first letter in the color of their name. It is
// decoration: the name stands beside it. The picture lies on another server, which can be away or
// have removed it.
import { computed, ref, watch } from 'vue';
import { hueOf } from '../lib/hue';

const props = withDefaults(defineProps<{
  name: string;
  /** Address of the portrait. */
  picture?: string;
  /** Letters to show without one, in place of the first. */
  initials?: string;
  size?: number;
}>(), { size: 20 });
/** Two are smaller, so that they leave the circle an edge. */
const letters = computed(() => props.initials || props.name.slice(0, 1).toUpperCase());
const missing = ref(false);
watch(() => props.picture, () => { missing.value = false; });
</script>

<template>
  <span class="person" :style="{ width: `${size}px`, height: `${size}px`, background: hueOf(name), fontSize: letters.length > 1 ? `${size * 0.46}px` : undefined }" aria-hidden="true">
    <img v-if="picture && !missing" :src="picture" alt="" referrerpolicy="no-referrer" @error="missing = true">
    <template v-else>{{ letters }}</template>
  </span>
</template>

<style scoped>
.person {
  display: grid;
  place-items: center;
  flex: none;
  overflow: hidden;
  border-radius: 50%;
  color: var(--hue-fg);
  font-size: var(--fs-xs);
  font-weight: var(--fw-medium);
}
img {
  width: 100%;
  height: 100%;
  object-fit: cover;
}
</style>
