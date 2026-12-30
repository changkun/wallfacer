<script setup lang="ts">
// The mark of the product, as it is drawn in brand.svg. Pressed, the ball rolls out of its
// door and back, once. In a link, which is pressed as a whole, it is no button of its own.
import { ref } from 'vue';
import drawing from './brand.svg?raw';

withDefaults(defineProps<{ /** Its width. */ size?: number; inLink?: boolean }>(), { size: 16 });

const rolls = ref(false);
</script>

<template>
  <!-- eslint-disable vue/no-v-html -- the markup is the drawing beside this file -->
  <component
    :is="inLink ? 'span' : 'button'" v-bind="inLink ? {} : { type: 'button', 'aria-label': t('Play logo animation') }"
    class="mark" :class="{ reach: !inLink, 'mark--rolls': rolls }" :style="{ width: `${size}px` }"
    @click="rolls = true" @animationend="rolls = false" v-html="drawing"
  />
  <!-- eslint-enable vue/no-v-html -->
</template>

<style scoped>
.mark {
  flex: none;
  padding: 0;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  cursor: pointer;
}
.mark :deep(svg) {
  display: block;
}
.mark--rolls :deep(circle) {
  animation: roll-out 0.5s;
}
</style>
