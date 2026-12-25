<template>
  <!-- What goes on with a note, over its text: sentences, and what can be done about it. -->
  <div class="note-line"><slot /></div>
</template>

<style scoped>
.note-line {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  margin-top: 12px;
  padding: 8px 8px 8px 12px;
  border-radius: var(--r-sm);
  background: var(--bg-sunk);
  color: var(--ink-2);
  font-size: var(--fs-base);
}
.note-line :slotted(p) {
  flex: 1 1 240px;
  min-width: 0;
  margin: 0;
  line-height: 1.5;
}
.note-line :slotted(p) > svg {
  display: inline-block;
  vertical-align: -2px;
}
.note-line :slotted([role='alert']) {
  color: var(--err-ink);
}
</style>
