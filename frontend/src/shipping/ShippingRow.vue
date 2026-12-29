<script setup lang="ts">
// One line of the page Shipping: its state, its name and the one fact that matters now, then
// what can be done. A press anywhere opens what it is about. What it has below the line comes
// with the arrow at its end, and with a press on the line where it is about nothing that has a
// page.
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
  /** When it was, at the end of the line. */
  mark?: string;
  /** The kind of a commit, as a color that the drawing above the list explains. */ hue?: string; kind?: string;
  person?: string;
  fact?: string; hint?: string; /** What the line has below it, as in "Checks". Without it there is nothing to open. */ more?: string;
}>();
const open = defineModel<boolean>('open', { default: false });
const toggle = () => { open.value = !open.value; };
const row = ref<HTMLElement | null>(null);
const press = besideControls(() => { if (props.to || props.href) row.value?.querySelector<HTMLElement>('a.ship-row__name')?.click(); else if (props.more) toggle(); });
</script>

<template>
  <li ref="row" class="ship-row" :class="{ 'ship-row--open': open && more, 'ship-row--opens': more || to || href }" @click="press">
    <StateGlyph v-if="dot" class="ship-row__glyph" :glyph="GLYPH_OF[dot]" :label="state ?? ''" />
    <span class="ship-row__text">
      <i v-if="hue" class="ship-row__kind" :style="{ background: hue }" :title="kind" />
      <RouterLink v-if="to" class="ship-row__name" :to="to" :title="name">{{ name }}</RouterLink>
      <a v-else-if="href" class="ship-row__name" :href="href" target="_blank" rel="noopener" :title="name">{{ name }}</a>
      <span v-else class="ship-row__name" :title="name">{{ name }}</span>
      <span v-if="fact" class="ship-row__fact" :title="hint">{{ fact }}</span>
    </span>
    <span v-if="$slots.default" class="ship-row__action"><slot /></span>
    <span v-if="person || mark" class="ship-row__end">
      <span v-if="person" :title="person"><PersonMark :name="person" :size="18" /></span>
      <span class="ship-row__mark" :title="hint">{{ mark }}</span>
    </span>
    <button v-if="more" type="button" class="icon-btn ship-row__arrow" :title="more" :aria-label="`${more} of ${name}`" :aria-expanded="open" @click="toggle"><AppIcon name="chevron-down" :size="14" /></button>
    <div v-if="open && more" class="ship-row__below" @click.stop>
      <slot name="below" />
      <div v-if="$slots.acts" class="ship-row__acts"><slot name="acts" /></div>
    </div>
  </li>
</template>

<style scoped>
/* Its ground reaches past the text, which stands at the edge of what is around it. */
.ship-row {
  display: grid;
  grid-template: minmax(max(36px, var(--touch)), auto) auto / auto minmax(0, 1fr) auto auto auto;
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
  line-height: 20px;
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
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
.ship-row__action {
  grid-column: 3;
  margin-left: 10px;
}
.ship-row__arrow {
  grid-column: 5;
  margin: 0 -6px 0 4px;
}
.ship-row__arrow > svg {
  transition: transform var(--dur-hover);
}
.ship-row__arrow[aria-expanded='true'] > svg {
  transform: rotate(180deg);
}
.ship-row__below {
  grid-column: 2 / -1;
  min-width: 0;
  padding: 0 0 8px;
  color: var(--ink-2);
  font-size: var(--fs-sm);
  line-height: 1.6;
  cursor: auto;
}
.ship-row__below :deep(> p) {
  margin: 0;
  overflow-wrap: anywhere;
}
.ship-row__below :deep(> p > a) {
  color: var(--ink);
}
.ship-row__acts {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin: 2px 0 0 -8px;
}
/* The fact stands right below the name, and what can be done beside both: 50px. */
@media (max-width: 600px) {
  .ship-row__text {
    flex-direction: column;
    align-items: stretch;
    gap: 0;
    padding-block: 6px;
  }
  .ship-row__fact {
    flex: none;
    font-size: var(--fs-sm);
    line-height: 18px;
  }
  .ship-row__end {
    min-width: 0;
    margin-left: 8px;
  }
  .ship-row__arrow {
    margin-left: 0;
  }
}
</style>
