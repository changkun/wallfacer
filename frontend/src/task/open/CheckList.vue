<script setup lang="ts">
// Lines that each begin with a mark for how the check stands. A press on one opens below it what
// there is for it, which is not loaded before.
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
        <component :is="c.opens ? 'summary' : 'div'" class="check" :class="{ 'check--text': c.text }">
          <AppIcon v-if="c.opens" class="check__opens" name="chevron-right" :size="12" />
          <span v-if="c.standing && !plain" class="check__mark"><AppIcon v-if="c.standing === 'shown'" name="check" :size="14" /><StateGlyph v-else :glyph="GLYPH[c.standing]" label="" :size="14" /></span>
          <MarkdownText v-if="c.text" class="check__says" :text="c.text" />
          <span v-else class="check__says">
            <code v-if="c.where" class="check__where" :title="c.where.title">{{ c.where.text }}</code>
            {{ c.name }}
            <span v-if="c.note" class="check__note check__rest">{{ c.note }}</span>
            <span v-if="c.word && !plain" class="check__note">{{ c.word }}</span>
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
.checks {
  margin: 0;
  padding: 0;
  list-style: none;
}
.checks > li {
  position: relative;
}
.checks > li + li {
  border-top: 1px solid var(--rule);
}
.check {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(36px, var(--touch));
  padding: 7px 8px 7px 26px;
  border-radius: var(--r-sm);
  list-style: none;
}
.checks--plain .check {
  padding-left: 0;
}
.check::-webkit-details-marker {
  display: none;
}
summary.check {
  padding-left: 6px;
  cursor: pointer;
}
summary.check:hover {
  background: var(--bg-hover);
}
.check__opens {
  flex: none;
  color: var(--ink-4);
}
details[open] > .check > .check__opens {
  rotate: 90deg;
}
/* Its mark stands beside the first line. */
.check--text {
  align-items: flex-start;
}
.check--text > .check__mark {
  height: 1.6em;
}
.check__mark {
  display: flex;
  flex: none;
  align-items: center;
  color: var(--ink-3);
}
.check__says {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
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
  border: 1px solid var(--rule);
  border-radius: var(--r-xs);
  object-fit: cover;
  object-position: top;
}
.check__by {
  display: flex;
  flex: none;
  gap: 4px;
}
/* It begins below the words of its line. */
.check__shown {
  padding: 4px 8px 14px 26px;
}
.check__below {
  padding: 0 8px 10px 26px;
}
/* A button is no part of what a press opens, so it lies over the end of the line. */
.check__step {
  position: absolute;
  top: 0;
  right: 4px;
  display: flex;
  align-items: center;
  height: max(36px, var(--touch));
}
li:has(> .check__step > button) .check {
  padding-right: 68px;
}
/* Its button has two words. */
.checks > .checks__named .check {
  padding-right: 100px;
}
@media (max-width: 860px) {
  li:has(> .check__step > button) .check {
    padding-right: 80px;
  }
  .checks > .checks__named .check {
    padding-right: 116px;
  }
}
</style>
