<script setup lang="ts">
// The row of a page in the rail; what the page has to say stands at its end.
import { RouterLink } from 'vue-router';
import AppIcon from '../ui/AppIcon.vue';
import type { NavItem } from './nav';
import { spoken, type PageSign as Sign } from '../ui/pageSign';
import PageSign from '../ui/PageSign.vue';

defineProps<{ item: NavItem; current: boolean; folded: boolean; sign?: Sign }>();
</script>

<template>
  <RouterLink
    :to="item.to" class="nav-btn" :class="{ active: current }" :aria-current="current ? 'page' : undefined"
    :title="folded ? item.label : undefined" :aria-label="spoken(item.label, sign)" :data-nav="item.id"
  >
    <span class="nav-ico"><AppIcon :name="item.icon" :size="18" /></span>
    <span class="nav-label">{{ item.label }}</span>
    <PageSign v-if="sign" :sign="sign" />
  </RouterLink>
</template>
