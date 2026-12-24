<script setup lang="ts">
import './styles/index.css';
import SiteNav from './SiteNav.vue';
import SiteFooter from './SiteFooter.vue';
</script>

<template>
  <div class="page-shell">
    <SiteNav />
    <main class="page-content"><slot /></main>
    <SiteFooter />
  </div>
</template>
