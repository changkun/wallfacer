<script setup lang="ts">
import { RouterLink } from 'vue-router';
import NarrowPage from './NarrowPage.vue';

defineProps<{ about?: string }>();
</script>

<template>
  <NarrowPage title="Page not found">
    <p v-if="about">{{ about }}</p>
    <RouterLink to="/" class="btn">Go to your organization</RouterLink>
  </NarrowPage>
</template>
