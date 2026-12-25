<script setup lang="ts">
// One line of the shipping page: its state, its name, the number or commit it is
// known by, and the one fact that matters now. A press on the name opens what it
// is about.
import type { RouteLocationRaw } from 'vue-router';
import StateDot from './StateDot.vue';
import type { Dot } from './facts';

defineProps<{ dot: Dot; state?: string; name: string; to?: RouteLocationRaw; href?: string; mark?: string; /** Where its number leads, when the name leads to a task. */ markHref?: string; fact?: string; hint?: string }>();
</script>

<template>
  <li class="ship-row">
    <StateDot class="ship-row__dot" :dot="dot" :label="state" />
    <RouterLink v-if="to" class="ship-row__name" :to="to" :title="name">{{ name }}</RouterLink>
    <a v-else-if="href" class="ship-row__name" :href="href" target="_blank" rel="noopener" :title="name">{{ name }}</a>
    <span v-else class="ship-row__name" :title="name">{{ name }}</span>
    <a v-if="markHref" class="ship-row__mark" :href="markHref" target="_blank" rel="noopener" :aria-label="`${mark} on GitHub`">{{ mark }}</a>
    <span v-else class="ship-row__mark">{{ mark }}</span>
    <span class="ship-row__fact" :title="hint">{{ fact }}</span>
    <span class="ship-row__action"><slot /></span>
  </li>
</template>

<style scoped>
.ship-row {
  display: grid;
  grid-template-columns: 16px minmax(0, 1.2fr) 72px minmax(0, 1.4fr) 72px;
  align-items: center;
  gap: 0 10px;
  min-height: 34px;
  padding: 0 10px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  transition: background-color var(--dur-hover);
}
.ship-row:hover {
  background: var(--bg-hover);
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
.ship-row__action {
  justify-self: end;
}
/* The number stands above the fact. */
@media (max-width: 600px) {
  .ship-row {
    grid-template-columns: 16px minmax(0, 1fr) auto;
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
  }
}
</style>
