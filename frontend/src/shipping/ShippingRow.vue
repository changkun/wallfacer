<script setup lang="ts">
// One line of the shipping page: its state, its name, the number or commit it is
// known by, and the one fact that matters now. A press anywhere opens what it is
// about. Where there is something behind the fact, a press beside the name shows
// that below the line.
import { ref } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { besideControls } from '../ui/besideControls';
import StateDot from './StateDot.vue';
import type { Dot } from './facts';

const props = defineProps<{
  dot: Dot; state?: string; name: string; to?: RouteLocationRaw; href?: string;
  mark?: string; /** Where its number leads, when the name leads to a task. */ markHref?: string;
  fact?: string; hint?: string; /** What the line has below it, as in "Checks". Without it there is nothing to open. */ more?: string;
}>();
const open = ref(false);
const toggle = () => { open.value = !open.value; };
const row = ref<HTMLElement | null>(null);
const press = besideControls(() => { if (props.more) toggle(); else row.value?.querySelector<HTMLElement>('a.ship-row__name')?.click(); });
</script>

<template>
  <li ref="row" class="ship-row" :class="{ 'ship-row--open': open && more, 'ship-row--opens': more || to || href }" @click="press">
    <StateDot class="ship-row__dot" :dot="dot" :label="state" />
    <RouterLink v-if="to" class="ship-row__name" :to="to" :title="name">{{ name }}</RouterLink>
    <a v-else-if="href" class="ship-row__name" :href="href" target="_blank" rel="noopener" :title="name">{{ name }}</a>
    <span v-else class="ship-row__name" :title="name">{{ name }}</span>
    <a v-if="markHref" class="ship-row__mark" :href="markHref" target="_blank" rel="noopener" :aria-label="`${mark} on GitHub`">{{ mark }}</a>
    <span v-else class="ship-row__mark">{{ mark }}</span>
    <button v-if="more" type="button" class="ship-row__fact ship-row__more" :title="hint" :aria-label="`${more} of ${name}: ${fact}`" :aria-expanded="open" @click="toggle">
      <span>{{ fact }}</span><AppIcon name="chevron-down" :size="13" />
    </button>
    <span v-else class="ship-row__fact" :title="hint">{{ fact }}</span>
    <span class="ship-row__action"><slot /></span>
    <div v-if="open && more" class="ship-row__below" @click.stop><slot name="below" /></div>
  </li>
</template>

<style scoped>
.ship-row {
  display: grid;
  grid-template-columns: 16px minmax(0, 1.2fr) 72px minmax(0, 1.4fr) auto;
  align-items: center;
  /* Of the line itself, so that it stays where it is when something opens below it. */
  grid-template-rows: minmax(34px, auto);
  gap: 0 10px;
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
.ship-row__dot {
  justify-self: center;
}
.ship-row__name {
  overflow: hidden;
  color: var(--ink);
  font-weight: var(--fw-medium);
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
a.ship-row__mark {
  justify-self: start;
  text-decoration: none;
}
a.ship-row__name:hover,
a.ship-row__mark:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.ship-row__mark {
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
.ship-row__fact {
  overflow: hidden;
  color: var(--ink-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.ship-row__more {
  display: inline-flex;
  align-items: center;
  justify-self: start;
  gap: 4px;
  max-width: 100%;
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
  display: flex;
  justify-self: end;
  /* That of the longest action, so that the columns of all rows are in line. */
  min-width: 128px;
  justify-content: flex-end;
}
.ship-row__below {
  grid-column: 2 / -1;
  min-width: 0;
  padding: 0 0 8px;
  cursor: auto;
}
/* The number stands above the fact. */
@media (max-width: 600px) {
  .ship-row {
    grid-template-columns: 16px minmax(0, 1fr) auto;
    grid-template-rows: none;
    padding: 6px 8px;
  }
  .ship-row .ship-row__mark {
    justify-self: end;
  }
  .ship-row__fact {
    grid-column: 2;
    grid-row: 2;
  }
  .ship-row__action {
    grid-column: 3;
    grid-row: 2;
    min-width: 0;
  }
}
</style>
