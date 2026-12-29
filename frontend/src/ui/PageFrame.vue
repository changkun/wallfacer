<script setup lang="ts">
// The frame of a page that is not a canvas of its own: one heading, its
// controls, and one of two widths. "reading" is for forms and lists, "full" for
// tables and graphs. On a narrow screen the controls go under the heading. With
// "fill" the page is at least as high as the window, and the panel of its tabs takes
// what the heading leaves. A page whose name is changed in its place has the fields for
// that in the slot "name". What a person has to see before the heading is in "before".
withDefaults(defineProps<{ title: string; description?: string; width?: 'reading' | 'full'; fill?: boolean }>(), { width: 'reading' });
</script>

<template>
  <main class="page" :class="[`page--${width}`, { 'page--fill': fill }]">
    <slot name="before" />
    <header class="page__head">
      <div class="page__name">
        <slot name="name">
          <h1 class="page__title">{{ title }}</h1>
          <p v-if="description" class="page__about">{{ description }}</p>
        </slot>
      </div>
      <div v-if="$slots.actions" class="page__actions"><slot name="actions" /></div>
    </header>
    <slot />
  </main>
</template>

<style scoped>
.page {
  --page-side: 28px;
  box-sizing: border-box;
  width: 100%;
  margin: 0 auto;
  padding: 24px var(--page-side) 40px;
}
.page--reading {
  max-width: 860px;
}
.page--fill,
.page--fill :deep(> .page-panel) {
  flex: 1 0 auto;
  display: flex;
  flex-direction: column;
}
.page__head {
  display: flex;
  flex-wrap: wrap;
  align-items: flex-end;
  justify-content: space-between;
  gap: 12px 20px;
  margin-bottom: 18px;
}
.page__name {
  flex: 1 1 280px;
  min-width: 0;
}
.page__title {
  margin: 0;
  font-size: var(--fs-2xl);
  font-weight: var(--fw-strong);
  letter-spacing: var(--ls-title);
  line-height: 1.25;
}
.page__about {
  margin: 4px 0 0;
  font-size: var(--fs-base);
  line-height: 1.5;
  color: var(--ink-3);
}
.page__actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}
@media (max-width: 720px) {
  .page {
    --page-side: 14px;
    padding: 16px var(--page-side) 32px;
  }
}
</style>
