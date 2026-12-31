<script setup lang="ts">
// An agent, a workflow or what one can begin with, in a list of them: its mark, its name, what
// is said of it, and how its last run ended. A press anywhere opens it. The router takes any address
// of the settings for the page on screen, which none of them is.
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import LastRun from './LastRun.vue';
import type { Run } from './usage';

defineProps<{ /** Without an address, a press is told to the list. */ to?: RouteLocationRaw; name: string; /** A word after the name, in grey. */ note?: string; run?: Run; title?: string; disabled?: boolean }>();
const emit = defineEmits<{ open: [] }>();
</script>

<template>
  <li class="row clickable overview-row" :title="title">
    <span class="overview-row__words">
      <span class="overview-row__what">
        <slot name="mark" />
        <RouterLink v-if="to" class="overview-row__name" :to="to" :aria-current="undefined">{{ name }}</RouterLink>
        <button v-else type="button" class="overview-row__name" :disabled="disabled" @click="emit('open')">{{ name }}</button>
        <span v-if="note" class="overview-row__note">{{ note }}</span>
      </span>
      <span v-if="$slots.default" class="overview-row__about"><slot /></span>
    </span>
    <LastRun v-if="run" class="row-end" :run="run" />
  </li>
</template>

<style scoped>
.overview-row {
  position: relative;
  gap: 12px;
}
.overview-row__words {
  display: flex;
  flex: 1;
  align-items: center;
  gap: 0 12px;
  min-width: 0;
  font-size: var(--fs-base);
}
.overview-row__what {
  display: flex;
  flex: 0 0 var(--overview-name);
  align-items: center;
  gap: var(--gap-inline);
  min-width: 0;
}
.overview-row__name,
.overview-row__about {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.overview-row__name {
  color: inherit;
  font-size: inherit;
  text-align: left;
  text-decoration: none;
}
/* The link covers the row, so it is pressed anywhere. */
.overview-row__name::after {
  content: '';
  position: absolute;
  inset: 0;
}
.overview-row__name:focus-visible {
  outline: none;
}
.overview-row:has(.overview-row__name:focus-visible) {
  outline: 2px solid var(--focus-ring);
  outline-offset: -2px;
}
.overview-row__note,
.overview-row__about {
  color: var(--ink-3);
}
.overview-row__note {
  flex: none;
}
.overview-row__about {
  flex: 1;
}
/* The page can be narrow in a wide window, beside the list of the settings and the chat. */
@container (max-width: 700px) {
  .overview-row__words {
    flex-direction: column;
    align-items: stretch;
    padding-block: 6px;
    line-height: 1.35;
  }
  .overview-row__what {
    flex: none;
  }
  .overview-row__about {
    font-size: var(--fs-sm);
    white-space: normal;
  }
  /* Below the name, and not below its mark of 20px. */
  .overview-row:has(.mark-tile) .overview-row__about {
    padding-left: calc(20px + var(--gap-inline));
  }
}
</style>
