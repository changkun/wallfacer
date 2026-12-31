<script setup lang="ts">
// What goes on at this moment, in one line. A light goes over the words, so that they are seen to
// live while they stay the same. Where they do not fit, what is before their end gives way.
import { computed } from 'vue';

const props = defineProps<{ text: string; /** The end of the text that stays, such as the name of a file. */ end?: string }>();
const start = computed(() => (props.end && props.text.endsWith(props.end) ? props.text.slice(0, -props.end.length) : props.text));
</script>

<template>
  <span class="live-words"><span class="live-words__start">{{ start }}</span><span v-if="start !== text" class="live-words__end">{{ end }}</span></span>
</template>

<style scoped>
/* --words is the color of the text. The light is outside of it at both ends of its way, so it does not jump. */
.live-words {
  display: flex;
  min-width: 0;
  background: linear-gradient(100deg, var(--words, var(--ink-2)) 42%, var(--ink-4) 50%, var(--words, var(--ink-2)) 58%) 100% 0 / 250% 100%;
  background-clip: text;
  color: transparent;
  white-space: nowrap;
  animation: shine 2.4s linear infinite;
}
.live-words > span {
  overflow: hidden;
  text-overflow: ellipsis;
}
.live-words__start {
  min-width: 0;
}
.live-words__end {
  flex: none;
  max-width: 75%;
}
</style>
