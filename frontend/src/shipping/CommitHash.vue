<script setup lang="ts">
// The short name of a commit, which leads to its changes.
import { computed } from 'vue';
import { commitLink } from '../lib/links';

const props = defineProps<{ folder: string; commit: string }>();
const short = computed(() => props.commit.slice(0, 7));
</script>

<template>
  <RouterLink class="link commit-hash reach" :to="commitLink(folder, commit)" :aria-label="t('Commit {0}', short)"><code>{{ short }}</code></RouterLink>
</template>

<style scoped>
/* What it stands on can be a link of its own, to something else. */
.commit-hash {
  position: relative;
  color: inherit;
  font-size: var(--fs-sm);
}
</style>
