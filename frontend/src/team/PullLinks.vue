<script setup lang="ts">
// The pull requests of a task of others, as one of the notes on its card. They lie above the
// link of the title, which covers the card.
import NoteLine from '../task/NoteLine.vue';
import { pullName } from './board';

defineProps<{ of: string[] }>();
</script>

<template>
  <NoteLine tone="neutral">
    {{ of.length === 1 ? t('Pull request') : t('Pull requests') }}
    <a v-for="address in of" :key="address" class="task-card__inline" :href="address" target="_blank" rel="noopener noreferrer" :title="address">{{ pullName(address) }}</a>
  </NoteLine>
</template>

<style scoped src="../board/card.css"></style>
