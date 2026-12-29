<script setup lang="ts">
// The button that sends what is in a field: its words, and at the foot of a phone the round one
// that every other app has there. A press on that one leaves the keyboard where it is.
import AppIcon from './AppIcon.vue';
import { useIsAtFoot } from './foot';

defineProps<{ label: string; busy?: boolean; disabled?: boolean; type?: 'button' | 'submit'; /** Everywhere without its words. */ icon?: boolean }>();
const atFoot = useIsAtFoot();
</script>

<template>
  <button v-if="atFoot || icon" :type="type ?? 'button'" class="icon-btn solid" :class="{ 'send-button': atFoot }" :aria-label="label" :disabled="disabled || busy" @mousedown.prevent>
    <AppIcon :name="busy ? 'spinner' : 'send'" :size="atFoot ? 18 : 15" />
  </button>
  <button v-else :type="type ?? 'button'" class="btn sm" :disabled="disabled || busy"><slot>{{ label }}</slot></button>
</template>

<style scoped>
.send-button {
  width: 36px;
  height: 36px;
  margin: 2px;
  border-radius: 50%;
}
</style>
