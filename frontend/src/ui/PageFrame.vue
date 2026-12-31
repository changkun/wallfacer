<script setup lang="ts">
// The frame of a page that is not a canvas of its own: its heading, its controls, and one
// of four widths. "column" is for settings and forms, where a value stands near its name,
// "reading" for lists with more in a row, "text" for a text that has its contents or comments
// beside it, and "full" for tables and graphs. The bar
// names the page, so there is a heading only for something else, such as the open agent;
// without one the controls are in the bar. One that comes with what is loaded has its room
// while the title is still the name of the page and something is said below it. On a narrow
// screen the controls go under the heading, or with "actionsInBar" into a tight bar. With "fill" the page is at least as high as the
// window, and the panel of its tabs takes what the heading leaves. A page whose name is
// changed in its place has the fields for that in the slot "name". What a person has to see
// before the heading is in "before".
import { computed, useSlots } from 'vue';
import { barIsTight, nameInBar, usePageHeading } from './bar';
import InBar from './InBar.vue';

const props = withDefaults(defineProps<{ title?: string; description?: string; width?: 'column' | 'reading' | 'text' | 'full'; fill?: boolean; actionsInBar?: boolean }>(), {
  title: '', description: '', width: 'reading',
});
const slots = useSlots();
const heading = computed(() => (props.title === nameInBar.value ? '' : props.title));
const comes = computed(() => !!props.description && props.title === nameInBar.value);
const hasHead = computed(() => !!(heading.value || slots.name || (props.title && props.description)));
usePageHeading(() => !!slots.name || !!heading.value.trim());
</script>

<template>
  <main class="page" :class="[`page--${width}`, { 'page--fill': fill, 'page--headless': !hasHead }]">
    <slot name="before" />
    <header v-if="hasHead" class="page__head">
      <div class="page__name">
        <slot name="name">
          <h1 v-if="heading.trim()" class="page__title">{{ heading }}</h1>
          <p v-else-if="heading || comes" class="page__title" aria-hidden="true">&nbsp;</p>
          <p v-if="description" class="page__about">{{ description }}</p>
        </slot>
      </div>
      <div v-if="$slots.actions" class="page__actions"><InBar place="tools" :off="!(actionsInBar && barIsTight)"><slot name="actions" /></InBar></div>
    </header>
    <InBar v-else-if="$slots.actions" place="tools"><slot name="actions" /></InBar>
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
.page--headless {
  padding-top: 16px;
}
.page--column {
  max-width: calc(720px + 2 * var(--page-side));
}
.page--reading {
  max-width: 860px;
}
/* 760px of text and 260px beside it, whose room stays when there is nothing in it. */
.page--text {
  max-width: 1116px;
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
  align-items: flex-start;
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
/* The dots of the last button end where the page does. */
.page__actions > :deep(.icon-btn:last-child) {
  margin-right: -7px;
}
.page__actions:empty {
  display: none;
}
@media (max-width: 720px) {
  .page {
    --page-side: var(--phone-side);
    padding: 16px var(--page-side) 32px;
  }
  .page--headless {
    padding-top: 12px;
  }
}
</style>
