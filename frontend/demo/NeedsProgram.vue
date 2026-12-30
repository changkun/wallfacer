<script setup lang="ts">
// Stands in for the parts of the console that the demo leaves out.
import EmptyPage from '../src/ui/EmptyPage.vue';

defineProps<{ line: string; guide: string }>();
</script>

<template>
  <EmptyPage :line="line">
    <RouterLink class="btn primary" :to="guide">Read the guide</RouterLink>
  </EmptyPage>
</template>
