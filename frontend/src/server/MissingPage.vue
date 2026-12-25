<script setup lang="ts">
import { RouterLink } from 'vue-router';
import NarrowPage from './NarrowPage.vue';

withDefaults(defineProps<{ about?: string }>(), { about: 'There is no page at this address.' });
</script>

<template>
  <NarrowPage title="Page not found">
    <p>{{ about }}</p>
    <RouterLink to="/" class="btn">Go to your organization</RouterLink>
  </NarrowPage>
</template>
