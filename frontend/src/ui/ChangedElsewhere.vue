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
  <section class="conflict" role="alert" :aria-label="of === 'note' ? t('The note was changed elsewhere') : t('The task was changed elsewhere')">
    <p>{{ of === 'note' ? t('This note was changed elsewhere.') : t('This task was changed elsewhere.') }} Your version is below and not saved. The other version:</p>
    <div class="conflict__text" tabindex="0"><slot /></div>
    <div class="conflict__choice">
      <button type="button" class="btn ghost" @click="$emit('mine')">Keep mine</button>
      <button type="button" class="btn ghost" @click="$emit('other')">Use other</button>
    </div>
  </section>
</template>

<style scoped>
.conflict {
  padding: 12px 14px;
  border-radius: var(--r-lg);
  background: var(--tint-neutral);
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
