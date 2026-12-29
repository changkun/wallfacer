<script setup lang="ts">
// The search or the filter of a page, in its bar. A tight bar has a button for it, and gives the
// field all its room until the person leaves it. The field itself is in the slot.
import { nextTick, ref } from 'vue';
import AppIcon from './AppIcon.vue';
import { barIsTight } from './bar';
import type { IconName } from './icons';

const props = withDefaults(defineProps<{ label: string; /** What is searched for now. */ text: string; icon?: IconName; /** Of the field in pixels, where the bar has room. */ width: number }>(), { icon: 'search' });
const emit = defineEmits<{ clear: [] }>();

// What a page finds only is not left without the words for it.
const open = ref(!!props.text);
const box = ref<HTMLElement | null>(null);
const button = ref<HTMLElement | null>(null);
async function focus() {
  open.value = true;
  await nextTick();
  box.value?.querySelector('input')?.focus();
}
async function leave() {
  open.value = false;
  emit('clear');
  await nextTick();
  button.value?.focus();
}
defineExpose({ focus });
</script>

<template>
  <button v-if="barIsTight && !open" ref="button" type="button" class="icon-btn" :aria-label="label" :title="label" @click="focus"><AppIcon :name="icon" /></button>
  <div v-else ref="box" class="topbar__yields" :class="{ topbar__alone: barIsTight }" :style="barIsTight ? undefined : { width: `${width}px` }" @keydown.esc="barIsTight && leave()">
    <slot />
    <button v-if="barIsTight" type="button" class="icon-btn" aria-label="Close search" title="Close search" @click="leave"><AppIcon name="close" /></button>
  </div>
</template>
