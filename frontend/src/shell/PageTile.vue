<script setup lang="ts">
// An entry of the navigation of a phone: in the sheet behind More its icon above its name, in the
// bar at the foot the icon alone. It is a link to a page, and without an address a button.
import { RouterLink } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import PageSign from '../ui/PageSign.vue';
import { spoken, type PageSign as Sign } from '../ui/pageSign';

defineProps<{ icon: IconName; label: string; /** Its name is not drawn. */ bare?: boolean; to?: string; current?: boolean; sign?: Sign }>();
</script>

<template>
  <component
    :is="to ? RouterLink : 'button'" :to="to" :type="to ? undefined : 'button'" class="page-tile" :class="{ 'page-tile--bare': bare }"
    :aria-current="current ? (to ? 'page' : 'true') : undefined" :aria-label="spoken(label, sign) ?? (bare ? label : undefined)" :title="bare ? label : undefined"
  >
    <AppIcon :name="icon" :size="bare ? 24 : 20" />
    <span v-if="!bare">{{ label }}</span>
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
/* Its middle is at the corner of the icon, that of a number as well as that of a dot. */
.page-tile--bare > .page-tile__sign {
  top: calc(50% - 11px);
  left: calc(50% + 13px);
  margin: 0;
  translate: -50% -50%;
}
</style>
