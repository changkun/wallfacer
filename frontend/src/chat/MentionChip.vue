<script setup lang="ts">
// A task or a spec that a text names: the mark of its state and its title, as they are now, and
// when it begins if that is planned. A press opens it. What nobody knows, or this person may not
// see, is the words that the text has.
//
// It is as high as its line, so that it moves none, and never wider than one. A copy of the text
// has the title alone, on the same line: for that nothing in it is a block or a flex item.
import { onMounted, ref } from 'vue';
import { RouterLink } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import type { ChipProps } from '../ui/named';
import StateGlyph from '../ui/StateGlyph.vue';
import { useNamed } from './named';

const props = defineProps<ChipProps>();
const known = useNamed(props.named);

// An answer that is being written is drawn anew with each word. The mark of what runs turns on as
// if it had always been there.
const root = ref<HTMLElement | { $el: HTMLElement } | null>(null);
onMounted(() => {
  const el = root.value && '$el' in root.value ? root.value.$el : root.value;
  for (const turning of el?.getAnimations?.({ subtree: true }) ?? []) turning.startTime = 0;
});
</script>

<template>
  <component
    :is="still || !known ? 'span' : RouterLink" v-if="known !== null" ref="root" class="mention" :class="{ 'mention--timed': known?.time }"
    :to="still ? undefined : known?.to" :title="known?.name"
  >
    <AppIcon v-if="known?.icon" class="mention__mark" :name="known.icon" />
    <StateGlyph v-else class="mention__mark" :class="{ 'mention__mark--unknown': !known }" :glyph="known?.glyph ?? 'todo'" :share="known?.share" :label="known?.label ?? ''" />
    <span class="mention__name">{{ known?.name ?? words }}</span>
    <span v-if="known?.time" class="mention__time">{{ known.time }}</span>
  </component>
  <template v-else>{{ words }}</template>
</template>

<style scoped>
.mention {
  display: inline-block;
  box-sizing: border-box;
  max-width: min(26em, 100% - 1em); /* a comma has room behind it */
  height: 1lh;
  margin: 1px;
  padding: 0 0.5em 0 0.4em;
  overflow: hidden;
  border-radius: var(--r-sm);
  background: var(--bg-hover);
  box-shadow: inset 0 0 0 1px var(--rule);
  color: var(--ink);
  font-weight: var(--fw-medium);
  line-height: calc(1lh - 2px);
  text-decoration: none;
  text-overflow: ellipsis;
  vertical-align: top;
  white-space: nowrap;
}
a.mention:hover {
  background: var(--bg-active);
}
.mention__mark {
  width: 1.07em;
  height: 1.07em;
  margin-right: 0.4em;
  vertical-align: -0.17em;
}
.mention__mark--unknown {
  visibility: hidden;
}
.mention__time {
  margin-left: 0.5em;
  color: var(--ink-3);
  font-weight: normal;
  user-select: none;
}
/* The end of a title is worth less than when it begins. */
.mention--timed > .mention__name {
  display: inline-block;
  max-width: 15em;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: top;
}
</style>
