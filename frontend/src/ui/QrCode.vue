<script setup lang="ts">
// An address for the camera of a phone. It is dark on white in both themes, since some
// cameras do not read it the other way round.
import { computed } from 'vue';
import { encode } from 'uqr';

const props = defineProps<{ text: string; label: string }>();

/** The empty edge that a camera needs to find it, in squares. */
const EDGE = 4;
const code = computed(() => encode(props.text, { border: EDGE }));
const squares = computed(() => code.value.data.flatMap((row, y) => row.flatMap((dark, x) => (dark ? [`M${x} ${y}h1v1h-1z`] : []))).join(''));
</script>

<template>
  <svg class="qr-code" role="img" :aria-label="label" :viewBox="`0 0 ${code.size} ${code.size}`" shape-rendering="crispEdges">
    <rect width="100%" height="100%" fill="#fff" />
    <path :d="squares" fill="#000" />
  </svg>
</template>

<style scoped>
.qr-code {
  display: block;
  flex: none;
  width: 176px;
  height: 176px;
  border-radius: var(--r-lg);
}
</style>
