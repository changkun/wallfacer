<script setup lang="ts">
// An entry of the navigation of a phone, its icon above its name: in the bar at the foot and in
// the sheet behind More. It is a link to a page, and without an address a button.
import { RouterLink } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import PageSign from '../ui/PageSign.vue';
import { spoken, type PageSign as Sign } from '../ui/pageSign';

defineProps<{ icon: IconName; label: string; to?: string; current?: boolean; sign?: Sign }>();
</script>

<template>
  <component
    :is="to ? RouterLink : 'button'" :to="to" :type="to ? undefined : 'button'" class="page-tile"
    :aria-current="current ? (to ? 'page' : 'true') : undefined" :aria-label="spoken(label, sign)"
  >
    <AppIcon :name="icon" :size="20" />
    <span>{{ label }}</span>
    <PageSign v-if="sign" class="page-tile__sign" :sign="sign" />
  </component>
</template>

<style scoped>
.page-tile {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 3px;
  min-width: 0;
  border-radius: calc(var(--r-float) - 5px);
  color: var(--ink-3);
  font-size: var(--fs-xs);
  font-weight: var(--fw-medium);
  line-height: 1.2;
  text-decoration: none;
  white-space: nowrap;
}
.page-tile[aria-current] {
  color: var(--ink);
}
.page-tile__sign {
  position: absolute;
  top: 4px;
  left: calc(50% + 6px);
}
</style>
