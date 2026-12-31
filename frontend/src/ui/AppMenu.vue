<script setup lang="ts" generic="Id extends string">
// A button that opens a list of commands. For choosing a value, use AppSelect.
import { computed, nextTick, ref, useId } from 'vue';
import AppIcon from './AppIcon.vue';
import type { IconName } from './icons';
import { useLayer } from './layers';
import MarkTile from './MarkTile.vue';
import { usePlace } from './place';

export interface MenuItem<Id extends string = string> {
  id: Id;
  label: string;
  icon?: IconName;
  /** The mark of something that people name, in place of an icon. */
  mark?: { name: string; icon?: IconName; hue?: string };
  /** A second line: what it does, or why it cannot be used now. */
  hint?: string;
  /** Its tooltip. */
  title?: string;
  danger?: boolean;
  disabled?: boolean;
  /** Draws a check mark in front; for a command that switches something. */
  checked?: boolean;
  /** Starts a new group. */
  separated?: boolean;
}

const props = withDefaults(defineProps<{
  items: MenuItem<Id>[];
  /** Names the button when it shows only an icon, and the menu. */
  label: string;
  icon?: IconName;
  /** The mark of what is chosen, in place of the icon. */
  mark?: MenuItem['mark'];
  align?: 'start' | 'end';
  buttonClass?: string;
  disabled?: boolean;
}>(), { icon: 'more', mark: undefined, align: 'end', buttonClass: 'icon-btn' });
const emit = defineEmits<{ select: [Id] }>();
/** For a screen that opens the menu by a key of its own. */
const open = defineModel<boolean>('open', { default: false });

const button = ref<HTMLElement | null>(null);
defineExpose({ button });
const list = ref<HTMLElement | null>(null);
const menuId = useId();
const style = usePlace(button, list, () => open.value, { align: props.align });
useLayer(list, () => open.value, {
  modal: false, anchor: button, close: () => { open.value = false; }, initialFocus: () => entries()[0] ?? list.value,
});

const usable = computed(() => props.items.filter((i) => !i.disabled));
function entries(): HTMLElement[] {
  return [...(list.value?.querySelectorAll<HTMLElement>('[role^="menuitem"]:not([aria-disabled="true"])') ?? [])];
}

function choose(item: MenuItem<Id>) {
  if (item.disabled) return;
  open.value = false;
  emit('select', item.id);
}

async function openAt(end: 'first' | 'last') {
  open.value = true;
  await nextTick();
  entries().at(end === 'first' ? 0 : -1)?.focus();
}

function onListKey(e: KeyboardEvent) {
  const all = entries();
  const at = all.indexOf(document.activeElement as HTMLElement);
  let to: HTMLElement | undefined;
  if (e.key === 'ArrowDown') to = all[(at + 1) % all.length];
  else if (e.key === 'ArrowUp') to = all.at(at <= 0 ? -1 : at - 1);
  else if (e.key === 'Home') to = all[0];
  else if (e.key === 'End') to = all.at(-1);
  else if (e.key.length === 1 && e.key !== ' ') to = typeahead(e.key, all, at);
  if (to) {
    e.preventDefault();
    to.focus();
  } else if (e.key === 'Tab') {
    e.preventDefault();
    open.value = false;
  }
}

function typeahead(key: string, all: HTMLElement[], at: number): HTMLElement | undefined {
  const starts = (i: number) => usable.value[i]?.label.toLowerCase().startsWith(key.toLowerCase());
  for (let step = 1; step <= all.length; step++) {
    const i = (at + step) % all.length;
    if (starts(i)) return all[i];
  }
  return undefined;
}
</script>

<template>
  <button
    ref="button" type="button" :class="[buttonClass, { on: open }]" :disabled="disabled"
    :aria-label="$slots.default ? undefined : label" :title="$slots.default ? undefined : label"
    aria-haspopup="menu" :aria-expanded="open" :aria-controls="open ? menuId : undefined"
    @click.stop="open = !open" @keydown.down.prevent="openAt('first')" @keydown.up.prevent="openAt('last')"
  >
    <slot><MarkTile v-if="mark" v-bind="mark" :size="16" /><AppIcon v-else :name="icon" /></slot>
  </button>
  <Teleport to="body">
    <ul v-if="open" :id="menuId" ref="list" class="app-menu floating" role="menu" tabindex="-1" :aria-label="label" :style="style" @keydown="onListKey">
      <template v-for="(item, i) in items" :key="item.id">
        <li v-if="item.separated && i > 0" class="app-menu__line" role="separator" />
        <li role="none">
          <button
            type="button" class="app-menu__item" :class="{ 'app-menu__item--danger': item.danger }"
            :role="item.checked === undefined ? 'menuitem' : 'menuitemcheckbox'" :aria-checked="item.checked"
            :aria-disabled="item.disabled || undefined" tabindex="-1" :title="item.title" :aria-label="item.hint ? item.label : undefined" :aria-description="item.hint" @click.stop="choose(item)"
          >
            <AppIcon v-if="item.checked !== undefined" name="check" :size="14" :class="{ 'app-menu__off': !item.checked }" />
            <MarkTile v-else-if="item.mark" v-bind="item.mark" :size="18" />
            <AppIcon v-else-if="item.icon" :name="item.icon" :size="14" />
            <span class="app-menu__text">
              {{ item.label }}
              <span v-if="item.hint" class="app-menu__hint">{{ item.hint }}</span>
            </span>
          </button>
        </li>
      </template>
    </ul>
  </Teleport>
</template>

<style scoped>
.app-menu {
  min-width: 180px;
  margin: 0;
  padding: var(--floating-in);
  overflow-y: auto;
  overscroll-behavior-y: contain;
  outline: none;
  list-style: none;
}
.app-menu > li + li:not(.app-menu__line) {
  margin-top: 2px;
}
.app-menu > .app-menu__line + li:not(.app-menu__line) {
  margin-top: 0;
}
.app-menu__item {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  width: 100%;
  padding: 7px 10px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  font-size: var(--fs-base);
  line-height: 1.35;
  text-align: left;
  cursor: pointer;
}
@media (max-width: 860px) {
  .app-menu__item {
    padding-block: 11.5px;
  }
}
.app-menu__item > svg {
  margin-top: 2px;
  color: var(--ink-3);
}
/* An icon beside marks takes the room of one, so all words begin at one line. */
.app-menu:has(.mark-tile) .app-menu__item > svg {
  margin-inline: 2px;
}
.app-menu__item:hover,
.app-menu__item:focus {
  outline: none;
  background: var(--bg-active);
}
.app-menu__item--danger,
.app-menu__item--danger > svg {
  color: var(--err-ink);
}
.app-menu__item[aria-disabled] {
  color: var(--ink-3);
  background: none;
  cursor: default;
}
.app-menu__off {
  visibility: hidden;
}
.app-menu__hint {
  display: block;
  max-width: 260px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.app-menu__line {
  height: 1px;
  margin: 4px 6px;
  background: var(--rule);
}
</style>
