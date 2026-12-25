<script setup lang="ts">
// The note was changed by somebody else while this person wrote in it. Both texts are
// there until one of them is chosen.
import MarkdownText from '../ui/MarkdownText.vue';
import { titleOf } from './facts';
import type { Note } from './server';

defineProps<{ mine: Pick<Note, 'title' | 'text'>; other: Note }>();
defineEmits<{ mine: []; other: [] }>();
</script>

<template>
  <section class="conflict" role="alert" aria-label="The note was changed elsewhere">
    <p>This note was changed elsewhere while you wrote. What you typed is below and is not saved yet. The other text is:</p>
    <div class="conflict__text" tabindex="0">
      <h2 v-if="other.title !== mine.title">{{ titleOf(other) }}</h2>
      <MarkdownText :text="other.text" />
    </div>
    <div class="conflict__choice">
      <button type="button" class="btn ghost" @click="$emit('mine')">Keep what I typed</button>
      <button type="button" class="btn ghost" @click="$emit('other')">Take the other text</button>
    </div>
  </section>
</template>

<style scoped>
.conflict {
  margin-top: 12px;
  padding: 12px 14px;
  border-radius: var(--r-lg);
  background: var(--bg-sunk);
  font-size: var(--fs-base);
}
p {
  margin: 0;
  line-height: 1.5;
}
.conflict__text {
  max-height: 240px;
  margin: 10px 0;
  padding: 10px 12px;
  overflow: auto;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  background: var(--bg-card);
}
h2 {
  margin: 0 0 6px;
  font-size: var(--fs-lg);
}
.conflict__choice {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
