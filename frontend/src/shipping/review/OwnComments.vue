<script setup lang="ts">
// The comments that the person has written on the lines of a pull request. A press shows one
// in its place.
import type { DiffFile } from '../../task/open/diff';
import AppIcon from '../../ui/AppIcon.vue';
import { isShown, nameOfComment, type ReviewComment } from './draft';

defineProps<{ comments: ReviewComment[]; files: readonly DiffFile[] }>();
const emit = defineEmits<{ show: [at: string]; remove: [name: string] }>();
</script>

<template>
  <ul class="own" aria-label="Comments">
    <li v-for="c in comments" :key="nameOfComment(c)">
      <button type="button" class="own__comment" :disabled="!isShown(files, c)" :title="isShown(files, c) ? t('Show {0}, line {1}', c.path, c.line) : t('This line is no longer in the changes. The comment is posted with your text.')" @click="emit('show', c.at)">
        <span class="own__text">{{ c.text.trim().split('\n')[0] || t('Empty comment') }}</span>
        <span class="own__place">{{ c.path.split('/').at(-1) }}:{{ c.line }}</span>
      </button>
      <button type="button" class="icon-btn sm" :aria-label="t('Remove the comment on {0}, line {1}', c.path, c.line)" title="Remove" @click="emit('remove', nameOfComment(c))"><AppIcon name="close" :size="12" /></button>
    </li>
  </ul>
</template>

<style scoped>
.own {
  margin: 0;
  padding: 0;
  list-style: none;
}
.own > li {
  display: flex;
  align-items: center;
  gap: 4px;
}
.own__comment {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: max(36px, var(--touch));
  margin-left: -8px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  font: inherit;
  font-size: var(--fs-base);
  color: var(--ink);
  text-align: left;
  cursor: pointer;
}
.own__comment:hover:not(:disabled) {
  background: var(--bg-hover);
}
.own__comment:disabled {
  cursor: default;
}
.own__text {
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.own__place {
  flex: none;
  max-width: 50%;
  overflow: hidden;
  font-size: var(--fs-sm);
  color: var(--ink-3);
  text-overflow: ellipsis;
}
</style>
