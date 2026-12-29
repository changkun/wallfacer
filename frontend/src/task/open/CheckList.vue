<script setup lang="ts">
// Lines that each begin with a mark for how the check stands. A press on one opens below it what
// there is for it, which is not loaded before.
import { reactive } from 'vue';
import AppIcon from '../../ui/AppIcon.vue';
import LogoMark from '../../ui/LogoMark.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import type { Glyph } from '../../lib/labels';
import { PHONE, useMedia } from '../../lib/useSize';
import type { Check, Standing } from './checks';

defineProps<{ checks: Check[]; label: string; /** Without how they stand, where nothing can be checked yet. */ plain?: boolean }>();
defineSlots<{ /** The button at the end of a line. */ step?: (props: { check: Check }) => unknown }>();

const GLYPH: Record<Exclude<Standing, 'shown'>, Glyph> = { open: 'todo', running: 'run', passed: 'done', failed: 'failed', unclear: 'wait' };
const phone = useMedia(PHONE);
/** The keys of those that were opened. */
const opened = reactive(new Set<string>());
</script>

<template>
  <ul class="checks" :class="{ 'checks--plain': plain }" :aria-label="label">
    <li v-for="c in checks" :key="c.key" :class="{ 'checks__named': c.step }">
      <component :is="c.opens ? 'details' : 'div'" @toggle="opened.add(c.key)">
        <component :is="c.opens ? 'summary' : 'div'" class="check">
          <AppIcon v-if="c.opens && !phone" class="check__opens" name="chevron-right" :size="12" />
          <span v-if="c.standing && !plain" class="check__mark"><AppIcon v-if="c.standing === 'shown'" name="check" :size="14" /><StateGlyph v-else :glyph="GLYPH[c.standing]" label="" :size="14" /></span>
          <MarkdownText v-if="c.text" class="check__says" :text="c.text" />
          <span v-else class="check__says">
            <code v-if="c.where" class="check__where" :title="c.where.title">{{ c.where.text }}</code>
            {{ c.name }}{{ c.note || (c.word && !plain) ? ' ' : '' }}<span v-if="c.note" class="check__note check__rest">{{ c.note }}</span>
            <span v-if="c.word && !plain" class="check__note">{{ c.word }}</span>
            <!-- Before the mark it would take its width from every line of the text. Where the words are cut, their … tells that there is more. A line can break before a picture and before room at the end of an element, but not at a word joiner, so the picture lies over a space between two of them. -->
            <span v-if="c.opens && phone" class="check__end">&#8288;&emsp;&#8288;<AppIcon class="check__opens" name="chevron-right" :size="12" /></span>
          </span>
          <template v-if="!plain">
            <img v-if="c.picture" class="check__picture" :src="c.picture" alt="" loading="lazy">
            <span v-if="c.by" class="check__by"><LogoMark v-for="b in c.by" :key="b.name" :name="b.logo" :label="b.name" :size="14" /></span>
          </template>
        </component>
        <div v-if="c.opens && opened.has(c.key)" class="check__shown"><component :is="c.opens.is" v-bind="c.opens.props" /></div>
      </component>
      <component :is="c.below.is" v-if="c.below" class="check__below" v-bind="c.below.props" />
      <div v-if="$slots.step" class="check__step"><slot name="step" :check="c" /></div>
    </li>
  </ul>
</template>

<style scoped>
/* A mark, an arrow and a button stand beside the first line, however many there are. */
.checks {
  --row: max(36px, var(--touch));
  --line: 20px;
  /* What the arrow takes before the mark. */
  --arrow: 20px;
  /* The ground of a line goes beyond the edge of the text, as that of a button does. */
  --out: 6px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.checks > li {
  /* What the button at its end takes. */
  --step: 0px;
  position: relative;
}
.checks > li + li {
  border-top: 1px solid var(--rule);
}
.check {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-inline: calc(-1 * var(--out));
  padding: calc((var(--row) - var(--line)) / 2) calc(var(--out) + var(--step)) calc((var(--row) - var(--line)) / 2) var(--out);
  border-radius: var(--r-sm);
  line-height: var(--line);
  list-style: none;
}
div.check {
  padding-left: calc(var(--out) + var(--arrow));
}
.checks--plain div.check {
  padding-left: var(--out);
}
.check::-webkit-details-marker {
  display: none;
}
summary.check {
  cursor: pointer;
}
summary.check:hover {
  background: var(--bg-hover);
}
.check__opens {
  color: var(--ink-4);
}
.check > .check__opens {
  margin-top: calc((var(--line) - 12px) / 2);
}
.check__end {
  position: relative;
}
.check__end > .check__opens {
  position: absolute;
  right: 0;
  bottom: calc((1lh - 12px) / 2 - 2px);
}
details[open] > .check .check__opens {
  rotate: 90deg;
}
.check__mark,
.check__by {
  display: flex;
  flex: none;
  align-items: center;
  height: var(--line);
}
.check__mark {
  color: var(--ink-3);
}
.check__by {
  gap: 4px;
}
.check__says {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
/* Markdown is a line of the list like the others, and not a text of its own. */
.check > .check__says {
  font-size: inherit;
  line-height: inherit;
}
.check__where {
  margin-right: 6px;
  color: var(--ink-3);
}
.check__note {
  margin-left: 6px;
  color: var(--ink-3);
}
summary.check > .check__says {
  display: -webkit-box;
  overflow: hidden;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}
details[open] > .check > .check__says {
  display: block;
}
/* What it opens has the whole of it. */
details[open] > .check .check__rest {
  display: none;
}
.check__picture {
  flex: none;
  width: 34px;
  height: 22px;
  margin-block: -1px;
  border: 1px solid var(--rule);
  border-radius: var(--r-xs);
  object-fit: cover;
  object-position: top;
}
/* It begins below the mark of its line. */
.check__shown {
  padding: 4px 0 14px var(--arrow);
}
.check__below {
  padding: 0 0 10px var(--arrow);
}
/* A button is no part of what a press opens, so it lies over the end of the line. */
.check__step {
  position: absolute;
  top: 0;
  right: 0;
  display: flex;
  align-items: center;
  height: var(--row);
}
.checks > li:has(> .check__step > button) {
  --step: 64px;
}
/* Its button has two words. */
.checks > li.checks__named:has(> .check__step > button) {
  --step: 96px;
}
@media (max-width: 860px) {
  .checks {
    --arrow: 0px;
  }
  .checks > li:has(> .check__step > button) {
    --step: 76px;
  }
  .checks > li.checks__named:has(> .check__step > button) {
    --step: 112px;
  }
}
</style>
