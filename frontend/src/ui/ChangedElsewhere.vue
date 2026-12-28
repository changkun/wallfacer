<script setup lang="ts">
// Somebody else has changed a text while this person wrote in it. Both are there until one
// of them is chosen: the other one is the content of this.
defineProps<{
  /** What the text belongs to, as in "note". */
  of: string;
}>();
defineEmits<{ mine: []; other: [] }>();
</script>

<template>
  <section class="conflict" role="alert" :aria-label="`The ${of} was changed elsewhere`">
    <p>This {{ of }} was changed elsewhere while you wrote. What you typed is below and is not saved yet. The other text is:</p>
    <div class="conflict__text" tabindex="0"><slot /></div>
    <div class="conflict__choice">
      <button type="button" class="btn ghost" @click="$emit('mine')">Keep what I typed</button>
      <button type="button" class="btn ghost" @click="$emit('other')">Take the other text</button>
    </div>
  </section>
</template>

<style scoped>
.conflict {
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
.conflict__choice {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}
</style>
