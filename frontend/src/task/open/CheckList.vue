<script setup lang="ts">
// Lines that each begin with a mark for how the check stands, and end with what can be done about
// it. A press on one opens below it what there is for it, which is not loaded before.
import { reactive } from 'vue';
import AppIcon from '../../ui/AppIcon.vue';
import LogoMark from '../../ui/LogoMark.vue';
import MarkdownText from '../../ui/MarkdownText.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import type { Glyph } from '../../lib/labels';
import type { Check, Standing } from './checks';

defineProps<{ checks: Check[]; label: string; /** Without how they stand, where nothing can be checked yet. */ plain?: boolean }>();
defineSlots<{ /** The button at the end of a line. */ step?: (props: { check: Check }) => unknown }>();

const GLYPH: Record<Exclude<Standing, 'shown'>, Glyph> = { open: 'todo', running: 'run', passed: 'done', failed: 'failed', unclear: 'wait' };
/** The keys of those that were opened. */
const opened = reactive(new Set<string>());
</script>

<template>
  <ul class="checks" :class="{ 'checks--plain': plain }" :aria-label="label">
    <li v-for="c in checks" :key="c.key" :class="{ 'checks__named': c.step }">
      <component :is="c.opens ? 'details' : 'div'" @toggle="opened.add(c.key)">
        <component :is="c.opens ? 'summary' : 'div'" class="check">
          <span v-if="c.standing && !plain" class="check__mark"><AppIcon v-if="c.standing === 'shown'" name="check" :size="14" /><StateGlyph v-else :glyph="GLYPH[c.standing]" label="" :size="14" /></span>
          <MarkdownText v-if="c.text" class="check__says" :text="c.text" />
          <span v-else class="check__says">
            <!-- Without the space between them, two parts are read out as one word. -->
            <template v-if="c.where"><code class="check__where" :title="c.where.title">{{ c.where.text }}</code>{{ ' ' }}</template>
            <span class="check__name">{{ c.name }}</span>
            <template v-if="c.note">{{ ' ' }}<span class="check__note check__rest">{{ c.note }}</span></template>
            <template v-if="c.word && !plain">{{ ' ' }}<span class="check__note">{{ c.word }}</span></template>
            <span v-if="c.opens" class="check__opens"><AppIcon name="chevron-right" :size="12" /></span>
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
/* A mark, an arrow and an action stand beside the first line, however many there are. */
.checks {
  --row: max(var(--h-control), var(--touch));
  --line: 20px;
  /* What the mark takes before the words. */
  --mark: 22px;
  /* The ground of a line goes beyond the edge of the text, as that of a button does. */
  --out: 8px;
  margin: 0;
  padding: 0;
  list-style: none;
}
.checks > li {
  /* What the action at its end takes. */
  --step: 0px;
  position: relative;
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
.check::-webkit-details-marker {
  display: none;
}
summary.check {
  cursor: pointer;
}
summary.check:hover {
  background: var(--bg-hover);
}
/* It follows the last word and is never alone in a line, because it takes no room there: that is
   beside all lines. Where the words are cut, their … tells that there is more. The arrow is no box
   of its own, because Safari would put a … before one after words that are whole. */
.check__says:has(> .check__opens) {
  padding-right: 18px;
}
.check__opens {
  margin-right: -18px;
  color: var(--ink-4);
  white-space: nowrap;
}
.check__opens > svg {
  margin-left: 6px;
  vertical-align: -1px;
}
details[open] > .check .check__opens > svg {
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
  margin-left: auto;
}
.check__says {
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
/* What is between two parts belongs to the end of the first, so that a second line begins at the edge. */
:is(.check__name, .check__rest):has(+ .check__note) {
  margin-right: 6px;
}
.check__note {
  color: var(--ink-3);
  font-size: var(--fs-sm);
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
  margin: -1px 0 -1px auto;
  border: 1px solid var(--rule);
  border-radius: var(--r-xs);
  object-fit: cover;
  object-position: top;
}
.check__picture + .check__by {
  margin-left: 0;
}
/* It begins below the words of its line. */
.check__shown {
  padding: 4px 0 14px var(--mark);
}
.check__below {
  padding: 0 0 10px var(--mark);
}
.checks--plain .check__below,
.check:not(:has(> .check__mark)) + .check__shown {
  padding-left: 0;
}
/* An action is no part of what a press opens, so it lies over the end of the line. It is pale,
   because every line has one, until the line is under the pointer or has the focus. */
.check__step {
  position: absolute;
  top: 0;
  right: 0;
  display: flex;
  align-items: center;
  height: var(--row);
}
.checks > li:not(:hover, :focus-within) > .check__step > :deep(.btn:not(.merges)) {
  color: var(--ink-3);
}
.checks > li:not(.checks__named):has(> .check__step > button) {
  --step: 40px;
}
/* One with a name of its own is as wide as that name, and its line opens nothing, so it stands
   beside the words and they end before it. */
.checks > li.checks__named:has(> .check__step > button) {
  --step: 0px;
  display: flex;
  align-items: flex-start;
  column-gap: 12px;
}
.checks__named > :has(> .check) {
  flex: 1;
  min-width: 0;
}
.checks__named > .check__step {
  position: static;
  flex: none;
  margin-left: auto;
}
.checks__named:has(> .check__below) {
  flex-wrap: wrap;
}
.checks__named > .check__below {
  order: 1;
  flex: 0 0 100%;
}
@media (max-width: 860px) {
  .checks {
    --line: 22px;
    --mark: 0px;
  }
  .checks > li:not(.checks__named):has(> .check__step > button) {
    --step: 44px;
  }
  /* Where they leave less than this for the words, they stand below. */
  .checks__named {
    flex-wrap: wrap;
  }
  .checks__named > :has(> .check) {
    flex-basis: 60%;
  }
}
</style>
