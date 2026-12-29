<script setup lang="ts">
// One line of the page Shipping: its state, its name and the one fact that matters now, then
// what can be done, who it is from, and at the end the time or number it is known by. A press
// anywhere opens what it is about. Where there is something behind the fact, it is shown
// below the line.
import { ref } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { besideControls } from '../ui/besideControls';
import PersonMark from '../ui/PersonMark.vue';
import StateGlyph from '../ui/StateGlyph.vue';
import { GLYPH_OF, type Dot } from './facts';

const props = defineProps<{
  /** Without one, the name begins where the line does. */
  dot?: Dot; state?: string; name: string; to?: RouteLocationRaw; href?: string;
  mark?: string; /** Where its number leads, when the name leads to a task. */ markHref?: string;
  /** The kind of a commit, as a color that the drawing above the list explains. */ hue?: string; kind?: string;
  person?: string;
  fact?: string; hint?: string; /** What the line has below it, as in "Checks". Without it there is nothing to open. */ more?: string;
}>();
const open = ref(false);
const toggle = () => { open.value = !open.value; };
const row = ref<HTMLElement | null>(null);
const press = besideControls(() => { if (props.more) toggle(); else row.value?.querySelector<HTMLElement>('a.ship-row__name')?.click(); });
</script>

<template>
  <li ref="row" class="ship-row" :class="{ 'ship-row--open': open && more, 'ship-row--opens': more || to || href }" @click="press">
    <StateGlyph v-if="dot" class="ship-row__glyph" :glyph="GLYPH_OF[dot]" :label="state ?? ''" />
    <span class="ship-row__text">
      <i v-if="hue" class="ship-row__kind" :style="{ background: hue }" :title="kind" />
      <RouterLink v-if="to" class="ship-row__name" :to="to" :title="name">{{ name }}</RouterLink>
      <a v-else-if="href" class="ship-row__name" :href="href" target="_blank" rel="noopener" :title="name">{{ name }}</a>
      <span v-else class="ship-row__name" :title="name">{{ name }}</span>
      <button v-if="more" type="button" class="ship-row__fact ship-row__more" :title="hint" :aria-label="`${more} of ${name}: ${fact}`" :aria-expanded="open" @click="toggle">
        <span>{{ fact }}</span><AppIcon name="chevron-down" :size="13" />
      </button>
      <span v-else-if="fact" class="ship-row__fact">{{ fact }}</span>
    </span>
    <span v-if="$slots.default" class="ship-row__action"><slot /></span>
    <span class="ship-row__end">
      <span v-if="person" :title="person"><PersonMark :name="person" :size="18" /></span>
      <a v-if="markHref" class="reach ship-row__mark" :href="markHref" target="_blank" rel="noopener" :aria-label="`${mark} on GitHub`">{{ mark }}</a>
      <span v-else class="ship-row__mark" :title="hint">{{ mark }}</span>
    </span>
    <div v-if="open && more" class="ship-row__below" @click.stop><slot name="below" /></div>
  </li>
</template>

<style scoped>
/* Its ground reaches past the text, which stands at the edge of what is around it. */
.ship-row {
  display: grid;
  grid-template: minmax(max(36px, var(--touch)), auto) auto / auto minmax(0, 1fr) auto auto;
  align-items: center;
  margin: 0 -10px;
  padding: 0 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  transition: background-color var(--dur-hover);
}
.ship-row--opens:hover:not(.ship-row--open) {
  background: var(--bg-hover);
}
.ship-row--opens {
  cursor: pointer;
}
.ship-row__glyph {
  margin-right: 10px;
}
.ship-row__text {
  grid-column: 2;
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
}
.ship-row__kind {
  flex: none;
  width: 8px;
  height: 8px;
  border-radius: var(--r-xs);
}
.ship-row__name {
  overflow: hidden;
  color: var(--ink);
  font-weight: var(--fw-medium);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ship-row__mark:any-link {
  text-decoration: none;
}
.ship-row__mark:any-link:hover {
  color: var(--ink);
  text-decoration: underline;
  text-underline-offset: 3px;
}
/* As wide in each row, so that people and times are two columns. */
.ship-row__end {
  grid-column: 4;
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 90px;
  margin-left: 14px;
}
.ship-row__mark {
  margin-left: auto;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  text-align: right;
  white-space: nowrap;
}
/* What it is called matters more than the end of a long fact. */
.ship-row__fact {
  flex: 0 1000 auto;
  overflow: hidden;
  color: var(--ink-3);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ship-row__more {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-width: 0;
  min-height: 26px;
  padding: 0;
  border: none;
  background: none;
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.ship-row__more:hover {
  color: var(--ink);
}
.ship-row__more > span {
  overflow: hidden;
  text-overflow: ellipsis;
}
.ship-row__more > svg {
  flex: none;
  color: var(--ink-4);
  transition: transform var(--dur-hover);
}
.ship-row__more[aria-expanded='true'] > svg {
  transform: rotate(180deg);
}
.ship-row__action {
  grid-column: 3;
  display: flex;
  justify-content: flex-end;
  margin-left: 10px;
}
.ship-row__below {
  grid-column: 2 / -1;
  min-width: 0;
  padding: 0 0 8px;
  cursor: auto;
}
/* The fact stands below the name, with what can be done beside it. */
@media (max-width: 600px) {
  .ship-row {
    padding: 4px 10px;
  }
  .ship-row__glyph {
    align-self: start;
    margin-top: 10px;
  }
  .ship-row__text {
    align-self: start;
    flex-wrap: wrap;
    padding-top: 8px;
    gap: 0 8px;
  }
  .ship-row__name {
    max-width: calc(100% - 16px);
  }
  .ship-row__fact {
    flex: 0 1 100%;
  }
  .ship-row__end {
    align-self: start;
    min-width: 0;
    height: 36px;
  }
  .ship-row:has(> .ship-row__action) > .ship-row__text {
    display: contents;
  }
  .ship-row:has(> .ship-row__action) .ship-row__name {
    align-self: start;
    grid-column: 2 / 4;
    max-width: none;
    padding-top: 8px;
  }
  .ship-row:has(> .ship-row__action) .ship-row__fact {
    grid-row: 2;
    grid-column: 2;
  }
  .ship-row__action {
    grid-row: 2;
    grid-column: 3 / -1;
    margin-bottom: 4px;
  }
}
</style>
