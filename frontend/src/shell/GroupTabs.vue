<script setup lang="ts">
// The pages of one entry of the navigation as tabs, in the bar in the place of the name of the page:
// the one that is open is its name.
import { RouterLink } from 'vue-router';
import { pageHasHeading } from '../ui/bar';
import { vGoesOn } from '../ui/goesOn';
import { vMarker } from '../ui/motion';
import { sideEnd } from '../ui/sideList';
import type { NavGroup, NavItem } from './nav';

defineProps<{ group: NavGroup; open: NavItem }>();
</script>

<template>
  <nav v-marker v-goes-on class="topbar__name topbar__name--tabs tabs" :class="{ 'topbar__name--apart': !sideEnd }" :aria-label="group.label">
    <component :is="page === open && !pageHasHeading ? 'h1' : 'span'" v-for="page in group.pages" :key="page.id">
      <RouterLink :to="page.to" class="tab" :class="{ on: page === open }" :aria-current="page === open ? 'page' : undefined">{{ page.label }}</RouterLink>
    </component>
  </nav>
</template>
