<script setup lang="ts">
// The comments that the person has written on the lines of a pull request. A press shows one
// in its place.
import type { DiffFile } from '../../task/open/diff';
import AppIcon from '../../ui/AppIcon.vue';
import ListHead from '../../ui/ListHead.vue';
import { isShown, nameOfComment, type ReviewComment } from './draft';

defineProps<{ comments: ReviewComment[]; files: readonly DiffFile[] }>();
const emit = defineEmits<{ show: [at: string]; remove: [name: string] }>();
</script>

<template>
  <section class="own">
    <ListHead name="Comments" :count="comments.length" />
    <ul aria-label="Comments">
      <li v-for="c in comments" :key="nameOfComment(c)">
        <button type="button" class="own__comment" :disabled="!isShown(files, c)" :title="isShown(files, c) ? `Show ${c.path}, line ${c.line}` : 'This line is no longer in the changes. The comment is posted with your text.'" @click="emit('show', c.at)">
          <span class="own__text">{{ c.text.trim().split('\n')[0] || 'Empty comment' }}</span>
          <span class="own__place">{{ c.path.split('/').at(-1) }}:{{ c.line }}<template v-if="!isShown(files, c)"> · Outdated</template></span>
        </button>
        <button type="button" class="icon-btn sm at-end" :aria-label="`Remove the comment on ${c.path}, line ${c.line}`" title="Remove" @click="emit('remove', nameOfComment(c))"><AppIcon name="close" :size="12" /></button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.own > .list-head {
  min-height: var(--h-control);
}
ul {
  margin: 0;
  padding: 0;
  list-style: none;
}
li {
  display: flex;
  align-items: center;
  gap: 4px;
}
.own__comment {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: baseline;
  gap: 10px;
  min-height: max(var(--h-control), var(--touch));
  margin-left: -8px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  line-height: max(var(--h-control), var(--touch));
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
  white-space: nowrap;
}
</style>
