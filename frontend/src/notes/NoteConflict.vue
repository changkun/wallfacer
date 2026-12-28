<script setup lang="ts">
// The note was changed by somebody else while this person wrote in it.
import ChangedElsewhere from '../ui/ChangedElsewhere.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import type { Note } from './server';

defineProps<{ mine: Pick<Note, 'title' | 'text'>; other: Note }>();
defineEmits<{ mine: []; other: [] }>();
</script>

<template>
  <ChangedElsewhere of="note" class="conflict" @mine="$emit('mine')" @other="$emit('other')">
    <h2 v-if="other.title !== mine.title">{{ other.name }}</h2>
    <MarkdownText :text="other.text" />
  </ChangedElsewhere>
</template>

<style scoped>
.conflict {
  margin-top: 12px;
}
h2 {
  margin: 0 0 6px;
  font-size: var(--fs-lg);
}
</style>
