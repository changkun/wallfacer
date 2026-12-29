<script setup lang="ts">
import { RouterLink } from 'vue-router';
import NarrowPage from './NarrowPage.vue';

defineProps<{ about?: string }>();
</script>

<template>
  <NarrowPage title="Not found">
    <p v-if="about">{{ about }}</p>
    <RouterLink to="/" class="btn lg">Home</RouterLink>
  </NarrowPage>
</template>
