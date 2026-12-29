<script setup lang="ts">
// Lines that each end with a mark for how the check stands. A press on one opens below it what
// there is for it, which is not loaded before.
import { reactive } from 'vue';
import AppIcon from '../../ui/AppIcon.vue';
import LogoMark from '../../ui/LogoMark.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import type { Glyph } from '../../lib/labels';
import type { Check, Standing } from './checks';

defineProps<{ checks: Check[]; label: string; /** Without how they stand, where nothing can be checked yet. */ plain?: boolean }>();

const GLYPH: Record<Exclude<Standing, 'shown'>, Glyph> = { open: 'todo', running: 'run', passed: 'done', failed: 'failed', unclear: 'wait', dismissed: 'cancelled' };
/** The keys of those that were opened. */
const opened = reactive(new Set<string>());
</script>

<template>
  <ul class="checks" :class="{ 'checks--plain': plain }" :aria-label="label">
    <li v-for="c in checks" :key="c.key">
      <component :is="c.opens ? 'details' : 'div'" @toggle="opened.add(c.key)">
        <component :is="c.opens ? 'summary' : 'div'" class="check">
          <AppIcon v-if="c.opens" class="check__opens" name="chevron-right" :size="12" />
          <span class="check__says">
            <code v-if="c.where" class="check__where" :title="c.where.title">{{ c.where.text }}</code>
            {{ c.name }}
            <span v-if="c.note" class="check__note">{{ c.note }}</span>
          </span>
          <template v-if="!plain">
          <img v-if="c.picture" class="check__picture" :src="c.picture" alt="" loading="lazy">
          <span v-if="c.by" class="check__by"><LogoMark v-for="b in c.by" :key="b.name" :name="b.logo" :label="b.name" :size="14" /></span>
          <span v-if="c.word" class="check__word">{{ c.word }}</span>
          <span v-if="c.fixed" class="check__fixed" role="img" aria-label="Failed before the change, passes now"><AppIcon name="close" :size="12" /><AppIcon name="forward" :size="10" /><AppIcon name="check" :size="14" /></span>
          <span v-else class="check__mark"><AppIcon v-if="c.standing === 'shown'" name="check" :size="14" /><StateGlyph v-else :glyph="GLYPH[c.standing]" label="" :size="14" /></span>
          </template>
        </component>
        <div v-if="c.opens && opened.has(c.key)" class="check__shown"><component :is="c.opens.is" v-bind="c.opens.props" /></div>
      </component>
    </li>
  </ul>
</template>

<style scoped>
.checks {
  margin: 0;
  padding: 0;
  list-style: none;
}
.checks > li + li {
  border-top: 1px solid var(--rule);
}
.check {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 36px;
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
details[open] > .check .check__note {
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
.check__word {
  flex: none;
  max-width: 45%;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  text-align: right;
}
.check__mark,
.check__fixed {
  display: flex;
  flex: none;
  align-items: center;
  gap: 2px;
  color: var(--ink-3);
}
/* It ends where the marks of the other lines do. */
.check__shown {
  padding: 4px 8px 14px 26px;
}
@media (max-width: 720px) {
  .check__word {
    max-width: 32%;
  }
}
</style>
