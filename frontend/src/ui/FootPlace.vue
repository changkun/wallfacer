<script setup lang="ts">
// The place at the foot of a phone for what AtFoot puts there: directly above the bar of the
// pages, or on the keyboard while that is up. The page goes on behind it. It belongs after
// what scrolls, in a column.
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import { useKeyboard } from '../lib/keyboard';
import type { Foot } from './foot';

const props = defineProps<{ of: Foot }>();
const { up, covers } = useKeyboard();
const GAP = 8;
const below = computed(() => (up.value ? `${covers.value + GAP}px` : undefined));
const floats = computed(() => props.of.has.every((it) => it.as === 'button'));

const box = ref<HTMLElement | null>(null);
const measure = () => { props.of.height.value = props.of.has.length ? box.value?.offsetHeight ?? 0 : 0; };
let sizes: ResizeObserver | undefined;
watch(box, (el) => {
  props.of.el.value = el;
  sizes?.disconnect();
  if (!el || typeof ResizeObserver === 'undefined') return;
  sizes = new ResizeObserver(measure);
  sizes.observe(el);
}, { flush: 'post' });
watch(() => props.of.has.length, measure, { flush: 'post' });
onBeforeUnmount(() => {
  sizes?.disconnect();
  props.of.el.value = null;
});
</script>

<template>
  <div class="foot-place">
    <div
      v-show="of.has.length" ref="box" class="foot-place__in" :class="{ 'cover cover--foot': !floats, 'foot-place__in--typing': up }"
      :style="{ '--foot-below': below, '--foot-covered': up ? `${covers}px` : undefined }"
    />
  </div>
</template>

<style scoped>
.foot-place {
  position: relative;
  z-index: 5;
  flex: none;
  height: 0;
}
.foot-place__in {
  /* What is written grows up to a part of what is seen. */
  --md-max: calc((100dvh - var(--foot-covered, 0px)) * 0.4);
  position: absolute;
  inset: auto 0 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  box-sizing: border-box;
  padding: 8px var(--phone-side) var(--foot-below);
  pointer-events: none;
}
.foot-place__in > :deep(*) {
  pointer-events: auto;
}
.foot-place__in > :deep(.at-foot--step) {
  order: -1;
}
.foot-place__in:has(.md-field--writing) > :deep(.at-foot--step),
.foot-place__in--typing > :deep(:is(.at-foot--step, .at-foot--button)) {
  display: none;
}
.foot-place__in > :deep(.at-foot--button) {
  align-self: flex-end;
}
</style>
