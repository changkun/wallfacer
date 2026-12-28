<script setup lang="ts">
// One line of the shipping page: its state, its name, the one fact that matters now,
// and the number, commit or time it is known by. A press anywhere opens what it is
// about. Where there is something behind the fact, a press beside the name shows
// that below the line.
import { ref } from 'vue';
import type { RouteLocationRaw } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import { besideControls } from '../ui/besideControls';
import StateDot from './StateDot.vue';
import type { Dot } from './facts';

const props = defineProps<{
  /** Without one, the name begins where the line does. */
  dot?: Dot; state?: string; name: string; to?: RouteLocationRaw; href?: string;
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
    <StateDot v-if="dot" class="ship-row__dot" :dot="dot" :label="state" />
    <span class="ship-row__text">
      <RouterLink v-if="to" class="ship-row__name" :to="to" :title="name">{{ name }}</RouterLink>
      <a v-else-if="href" class="ship-row__name" :href="href" target="_blank" rel="noopener" :title="name">{{ name }}</a>
      <span v-else class="ship-row__name" :title="name">{{ name }}</span>
      <button v-if="more" type="button" class="ship-row__fact ship-row__more" :title="hint" :aria-label="`${more} of ${name}: ${fact}`" :aria-expanded="open" @click="toggle">
        <span>{{ fact }}</span><AppIcon name="chevron-down" :size="13" />
      </button>
      <span v-else-if="fact" class="ship-row__fact" :title="hint">{{ fact }}</span>
    </span>
    <a v-if="markHref" class="ship-row__mark" :href="markHref" target="_blank" rel="noopener" :aria-label="`${mark} on GitHub`">{{ mark }}</a>
    <span v-else class="ship-row__mark" :title="hint">{{ mark }}</span>
    <span v-if="$slots.default" class="ship-row__action"><slot /></span>
    <div v-if="open && more" class="ship-row__below" @click.stop><slot name="below" /></div>
  </li>
</template>

<style scoped>
.ship-row {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  align-items: center;
  /* Of the line itself, so that it stays where it is when something opens below it. */
  grid-template-rows: minmax(34px, auto);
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
  margin-right: 10px;
}
.ship-row__text {
  grid-column: 2;
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-width: 0;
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
  text-decoration: none;
}
a.ship-row__name:hover,
a.ship-row__mark:hover {
  text-decoration: underline;
  text-underline-offset: 3px;
}
.ship-row__mark {
  margin-left: 14px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}
/* What it is called matters more than the end of a long fact. */
.ship-row__fact {
  flex: 0 4 auto;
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
  display: flex;
  justify-content: flex-end;
  /* That of the longest action, so that the columns of all rows are in line. */
  min-width: 128px;
  margin-left: 10px;
}
/* Its word ends where the line does. */
.ship-row__action > :deep(.btn.quiet) {
  margin-right: -8px;
}
.ship-row__below {
  grid-column: 2 / -1;
  min-width: 0;
  padding: 0 0 8px;
  cursor: auto;
}
/* The fact stands below the name. */
@media (max-width: 600px) {
  .ship-row {
    grid-template-rows: auto;
    padding: 8px;
  }
  .ship-row__dot {
    align-self: start;
    margin-top: 5px;
  }
  .ship-row__text {
    flex-direction: column;
    align-items: flex-start;
    gap: 0;
  }
  .ship-row__text > * {
    max-width: 100%;
  }
  .ship-row__action {
    min-width: 0;
  }
}
</style>
