<script setup lang="ts">
// The portrait of a person, or their first letter. It is decoration: the name
// stands beside it. The picture lies on another server, which can be away or
// have removed it.
import { ref, watch } from 'vue';

const props = withDefaults(defineProps<{
  name: string;
  /** Address of the portrait. */
  picture?: string;
  /** Letters to show without one, in place of the first. */
  initials?: string;
  size?: number;
}>(), { size: 20 });
const missing = ref(false);
watch(() => props.picture, () => { missing.value = false; });
</script>

<template>
  <span class="person" :style="{ width: `${size}px`, height: `${size}px` }" aria-hidden="true">
    <img v-if="picture && !missing" :src="picture" alt="" referrerpolicy="no-referrer" @error="missing = true">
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
