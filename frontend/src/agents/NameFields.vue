<script setup lang="ts">
// The name of an agent or a workflow and what it is for, in the place where a page says them.
// They look like text until the person goes to them.
defineProps<{ placeholder: string; about: string }>();
const name = defineModel<string>('name', { required: true });
const description = defineModel<string>('description', { required: true });
</script>

<template>
  <div class="name-fields">
    <div v-if="$slots.mark" class="name-fields__mark"><slot name="mark" /></div>
    <div class="name-fields__texts"><h1><input v-model="name" type="text" class="name-fields__name" aria-label="Name" :placeholder="placeholder" autocomplete="off"></h1>
    <input v-model="description" type="text" class="name-fields__about" :aria-label="about" :placeholder="about" autocomplete="off"></div>
  </div>
</template>

<style scoped>
.name-fields {
  display: flex;
  align-items: center;
  gap: 14px;
}
.name-fields__mark {
  flex: none;
}
.name-fields__texts {
  flex: 1;
  min-width: 0;
}
.name-fields h1 {
  margin: 0;
  font-size: inherit;
}
.name-fields input {
  display: block;
  box-sizing: border-box;
  width: calc(100% + 8px);
  margin: 0 0 0 -8px;
  padding: 1px 7px;
  border: 1px solid transparent;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  text-overflow: ellipsis;
}
.name-fields input:hover {
  border-color: var(--rule-2);
}
.name-fields input:focus {
  border-color: var(--ink-4);
  background: var(--bg-card);
  outline: none;
}
.name-fields input::placeholder {
  color: var(--ink-4);
}
.name-fields .name-fields__name {
  min-height: var(--touch);
  font-size: var(--fs-2xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
  line-height: 1.25;
}
.name-fields .name-fields__about {
  min-height: var(--touch);
  margin-top: calc(1px - var(--touch) / 5);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.name-fields .name-fields__about:not(:focus) {
  color: var(--ink-3);
}
</style>
