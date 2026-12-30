<script setup lang="ts">
// The tools above a text. The row is one stop for Tab, and the arrow keys move in it.
import { computed, onMounted, ref } from 'vue';
import AppIcon from '../AppIcon.vue';
import AppMenu, { type MenuItem } from '../AppMenu.vue';
import type { IconName } from '../icons';
import { hint, type ShortcutId } from '../shortcuts';
import type { Format } from './formats';
import { t } from '../../i18n';

const props = defineProps<{ on: readonly Format[] }>();
const emit = defineEmits<{ use: [Format] }>();

interface Tool { id: Format; label: string; icon: IconName; key?: ShortcutId }
const WORDS: Tool[] = [
  { id: 'strong', label: t('Bold'), icon: 'bold', key: 'strong' },
  { id: 'em', label: t('Italic'), icon: 'italic', key: 'em' },
  { id: 'strike', label: t('Strikethrough'), icon: 'strike', key: 'strike' },
];
const LINES: Tool[] = [
  { id: 'link', label: t('Link'), icon: 'link', key: 'link' },
  { id: 'numbers', label: t('Numbered list'), icon: 'numbers', key: 'numbers' },
  { id: 'bullets', label: t('Bullets'), icon: 'bullets', key: 'bullets' },
];
/** In a narrow field these are in a menu. */
const MORE: Tool[] = [
  { id: 'quote', label: t('Quote'), icon: 'quote', key: 'quote' },
  { id: 'code', label: t('Code'), icon: 'code', key: 'code' },
  { id: 'block', label: t('Code block'), icon: 'code-block' },
  { id: 'rule', label: t('Divider'), icon: 'divider' },
];

const isOn = (id: Format) => props.on.includes(id);
const styles = computed<MenuItem<Format>[]>(() => [
  { id: 'text', label: t('Text'), checked: isOn('text') },
  { id: 'h1', label: t('Heading 1'), checked: isOn('h1') },
  { id: 'h2', label: t('Heading 2'), checked: isOn('h2') },
  { id: 'h3', label: t('Heading 3'), checked: isOn('h3') },
]);
const isHeading = computed(() => props.on.some((f) => /^h\d$/.test(f)));
const more = computed<MenuItem<Format>[]>(() => MORE.map(({ id, label, icon }) => ({ id, label, icon })));
const title = (tool: Tool) => (tool.key ? `${tool.label} (${hint(tool.key)})` : tool.label);

const bar = ref<HTMLElement | null>(null);
/** The buttons that can be seen: which ones they are depends on the width. */
const buttons = () => [...bar.value!.querySelectorAll('button')].filter((b) => b.checkVisibility?.() ?? true);
function reach(button: HTMLButtonElement | undefined) {
  if (!button) return;
  for (const b of bar.value!.querySelectorAll('button')) b.tabIndex = b === button ? 0 : -1;
}
onMounted(() => reach(buttons()[0]));

const STEPS: Record<string, (i: number, n: number) => number> = {
  ArrowRight: (i, n) => (i + 1) % n,
  ArrowLeft: (i, n) => (i - 1 + n) % n,
  Home: () => 0,
  End: (_, n) => n - 1,
};
function onKeydown(e: KeyboardEvent) {
  const step = STEPS[e.key];
  const all = buttons();
  const at = all.indexOf(e.target as HTMLButtonElement);
  if (!step || at < 0) return;
  e.preventDefault();
  const to = all[step(at, all.length)];
  reach(to);
  to.focus();
}
</script>

<template>
  <!-- A press leaves the cursor in the text. -->
  <div ref="bar" class="format-bar" role="toolbar" aria-label="Format" @keydown="onKeydown" @mousedown.prevent>
    <button
      v-for="tool in WORDS" :key="tool.id" type="button" class="icon-btn sm" :class="{ on: isOn(tool.id) }"
      :aria-label="tool.label" :aria-pressed="isOn(tool.id)" :title="title(tool)" @click="emit('use', tool.id)"
    ><AppIcon :name="tool.icon" :size="14" /></button>
    <AppMenu :items="styles" label="Text style" icon="heading" align="start" :button-class="isHeading ? 'icon-btn sm on' : 'icon-btn sm'" @select="emit('use', $event)" />
    <span class="format-bar__line" />
    <button
      v-for="tool in LINES" :key="tool.id" type="button" class="icon-btn sm" :class="{ on: isOn(tool.id) }"
      :aria-label="tool.label" :aria-pressed="isOn(tool.id)" :title="title(tool)" @click="emit('use', tool.id)"
    ><AppIcon :name="tool.icon" :size="14" /></button>
    <span class="format-bar__line" />
    <button
      v-for="tool in MORE" :key="tool.id" type="button" class="icon-btn sm format-bar__wide" :class="{ on: isOn(tool.id) }"
      :aria-label="tool.label" :aria-pressed="tool.id === 'rule' ? undefined : isOn(tool.id)" :title="title(tool)" @click="emit('use', tool.id)"
    ><AppIcon :name="tool.icon" :size="14" /></button>
    <AppMenu :items="more" label="More formats" button-class="icon-btn sm format-bar__narrow" @select="emit('use', $event)" />
  </div>
</template>

<style scoped>
.format-bar {
  display: flex;
  align-items: center;
  gap: 2px;
  container-type: inline-size;
}
.format-bar__line {
  flex: none;
  width: 1px;
  height: 14px;
  margin: 0 5px;
  background: var(--rule);
}
.format-bar :deep(.format-bar__narrow) {
  display: none;
}
/* The whole row takes this much with a pointer. */
@container (max-width: 340px) {
  .format-bar__wide {
    display: none;
  }
  .format-bar :deep(.format-bar__narrow) {
    display: inline-flex;
  }
}
/* On a phone each is as large as a finger needs, and shares the line with the others where
   that is too narrow for all of them. */
@media (max-width: 860px) {
  .format-bar {
    gap: 0;
  }
  .format-bar__line {
    margin: 0 1px;
  }
  .format-bar :deep(.icon-btn) {
    flex: 0 1 40px;
    min-width: 0;
    height: 40px;
    margin-block: 0;
  }
}
@media (max-width: 860px) {
  @container (max-width: 460px) {
    .format-bar__wide {
      display: none;
    }
    .format-bar :deep(.format-bar__narrow) {
      display: inline-flex;
    }
  }
}
</style>
