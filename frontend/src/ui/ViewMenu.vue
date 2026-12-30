<script setup lang="ts" generic="V extends View">
// The button View of a page, see lib/display: its arrangements as drawings of what is on it, and
// a row for each other choice. The page names both; what it does not name is not offered.
import { nextTick, ref, watch } from 'vue';
import type { Arrangement, Row, View } from '../lib/display';
import AppIcon from './AppIcon.vue';
import AppPanel from './AppPanel.vue';
import AppSegments from './AppSegments.vue';
import AppSelect from './AppSelect.vue';
import { barIsTight, useBarPanel } from './bar';
import ViewDrawing from './ViewDrawing.vue';
import { t } from '../i18n';

const props = defineProps<{
  view: V;
  arrangements: readonly Arrangement<V['layout']>[];
  rows: readonly Row[];
}>();
const emit = defineEmits<{
  change: [Partial<V>];
  /** The menu was opened or closed, for what is loaded only for its drawings. */
  open: [boolean];
}>();

const { open, button, anchor } = useBarPanel(() => ({ id: 'view', label: t('View'), icon: 'view' }));
watch(open, (now) => emit('open', now));

const set = (key: string, value: unknown) => emit('change', { [key]: value } as Partial<V>);
const valueOf = (key: string) => props.view[key as keyof V] as string;

const tiles = ref<HTMLElement | null>(null);
const STEPS: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 };
async function onKey(e: KeyboardEvent) {
  const by = STEPS[e.key];
  if (!by) return;
  e.preventDefault();
  const { arrangements: all, view } = props;
  set('layout', all[(all.findIndex((a) => a.value === view.layout) + by + all.length) % all.length].value);
  await nextTick();
  tiles.value?.querySelector<HTMLElement>('[aria-checked="true"]')?.focus();
}
</script>

<template>
  <button v-if="!barIsTight" ref="button" type="button" class="icon-btn" :class="{ on: open }" aria-label="View" title="View" aria-haspopup="dialog" :aria-expanded="open" @click="open = !open"><AppIcon name="view" /></button>
  <AppPanel v-model:open="open" :anchor="anchor" label="View" align="end">
    <div class="view-menu">
      <div ref="tiles" class="view-menu__tiles" role="radiogroup" aria-label="Layout" @keydown="onKey">
        <button v-for="a in arrangements" :key="a.value" type="button" class="view-menu__tile" role="radio" :aria-checked="view.layout === a.value" :tabindex="view.layout === a.value ? 0 : -1" @click="set('layout', a.value)">
          <ViewDrawing class="view-menu__drawing" :of="a.picture" />{{ a.label }}
        </button>
      </div>
      <div v-if="rows.length" class="view-menu__rows">
        <div v-for="r in rows" :key="r.key" class="view-menu__row">
          <span>{{ r.label }}</span>
          <AppSegments v-if="r.few" :model-value="valueOf(r.key)" :options="r.options" :label="r.label" @update:model-value="set(r.key, $event)" />
          <AppSelect v-else :model-value="valueOf(r.key)" :options="[...r.options]" :aria-label="r.label" small @update:model-value="set(r.key, $event)" />
        </div>
      </div>
    </div>
  </AppPanel>
</template>

<style scoped>
.view-menu {
  max-width: calc(100vw - 18px); /* the panel has a border */
}
.view-menu__tiles {
  display: flex;
  gap: 14px;
  padding: 14px 14px 10px;
}
.view-menu__tile {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
  color: var(--ink-2);
  font-size: var(--fs-sm);
  cursor: pointer;
}
/* The frame of the focus lies around the drawing and its name, clear of the ring of the choice. */
.view-menu__tile:focus-visible {
  outline-offset: 3px;
}
.view-menu__drawing {
  box-shadow: 0 0 0 1px var(--rule);
}
.view-menu__tile:hover .view-menu__drawing {
  box-shadow: 0 0 0 1px var(--ink-4);
}
.view-menu__tile[aria-checked="true"] .view-menu__drawing {
  box-shadow: 0 0 0 2px var(--ink);
}
.view-menu__rows {
  padding: 4px 14px 8px;
  border-top: 1px solid var(--rule);
}
.view-menu__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: max(34px, var(--touch));
  color: var(--ink-2);
}
</style>
