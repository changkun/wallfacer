<script setup lang="ts">
// Where one thing in the Inbox is, as far as that is not the same for all of them.
import type { InboxItem } from '../api/types.gen';
import ProjectTile from '../projects/ProjectTile.vue';

defineProps<{ project?: NonNullable<InboxItem['project']>; workspace: string; /** Of the tile. */ size: number }>();
</script>

<template>
  <span class="inbox-place">
    <template v-if="project"><ProjectTile :project="project" :size="size" /><span class="inbox-place__of">{{ project.name }}</span></template>
    <span v-if="workspace" class="inbox-place__of">{{ workspace }}</span>
  </span>
</template>

<style scoped>
.inbox-place {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.inbox-place__of {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* The dot has the room of a space at both sides. */
.inbox-place__of + .inbox-place__of {
  margin-left: -2px;
}
.inbox-place__of + .inbox-place__of::before {
  content: '· ';
}
</style>
