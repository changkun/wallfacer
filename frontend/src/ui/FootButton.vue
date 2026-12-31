<script setup lang="ts">
// What a person does most on a list, such as "New task": on a phone a round button beside the bar at
// the foot, and only while that is there. A wider window has it where the page puts it: the slot.
import { PHONE, useMedia } from '../lib/useSize';
import AppIcon from './AppIcon.vue';
import { places } from './bar';

defineProps<{ label: string }>();
defineEmits<{ press: [] }>();
const phone = useMedia(PHONE);
</script>

<template>
  <Teleport v-if="phone && places.foot.value" :to="places.foot.value">
    <button type="button" class="foot-button" :aria-label="label" :title="label" @click="$emit('press')"><AppIcon name="add" :size="24" /></button>
  </Teleport>
  <slot v-else-if="!phone" />
</template>

<style scoped>
.foot-button {
  display: grid;
  place-items: center;
  width: var(--h-bottombar);
  height: var(--h-bottombar);
  border: none;
  border-radius: 50%;
  background: var(--ink);
  color: var(--bg);
  box-shadow: var(--sh-pop);
  cursor: pointer;
  animation: unfold var(--dur-in) var(--ease-fluid);
  transition: scale var(--dur-hover);
}
.foot-button:active {
  scale: 0.94;
}
</style>
