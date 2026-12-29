<script setup lang="ts" generic="T extends string | number">
// Chooses one value from a list. The value keeps its type, so a number stays a
// number. For a list of commands, use AppMenu.
import { computed, nextTick, ref, useId, watch, type ComponentPublicInstance } from 'vue';
import AppIcon from './AppIcon.vue';
import type { IconName } from './icons';
import { useLayer } from './layers';
import { usePlace } from './place';
import SelectButton from './SelectButton.vue';

interface Option<V> {
  value: V;
  label: string;
  /** A second line, such as why the option cannot be chosen. */
  hint?: string;
  /** Its tooltip. */
  title?: string;
  disabled?: boolean;
  /** The heading over it and those after it with the same. */
  group?: string;
}

const props = withDefaults(defineProps<{
  modelValue: T;
  options: Option<T>[];
  ariaLabel?: string;
  title?: string;
  /** Shown when no option has the value. */
  placeholder?: string;
  /** What the button says in place of the option that is chosen. */
  text?: string;
  disabled?: boolean;
  /** Fills the width of its container. */
  block?: boolean;
  /** Without a frame, for the content of a page: words and an arrow. */
  small?: boolean;
  /** One of several in a line, with its mark; grey while the value is the usual one. See SelectButton. */
  inline?: boolean;
  icon?: IconName;
  usual?: boolean;
}>(), { ariaLabel: 'Select', placeholder: 'Select…', title: undefined, text: undefined, icon: undefined, block: false });
const emit = defineEmits<{ 'update:modelValue': [T] }>();

const open = ref(false);
const trigger = ref<ComponentPublicInstance | null>(null);
const button = computed(() => trigger.value?.$el as HTMLElement | undefined ?? null);
const list = ref<HTMLElement | null>(null);
const at = ref(0);
const id = useId();

const selected = computed(() => props.options.findIndex((o) => o.value === props.modelValue));
const style = usePlace(button, list, () => open.value, { matchWidth: true });
useLayer(list, () => open.value, { modal: false, anchor: button, close, initialFocus: () => list.value });

function close() { open.value = false; }

function toggle() {
  if (!open.value) at.value = Math.max(0, selected.value);
  open.value = !open.value;
}

function choose(option: Option<T> | undefined) {
  if (!option || option.disabled) return;
  close();
  if (option.value !== props.modelValue) emit('update:modelValue', option.value);
}

/** The next option that can be chosen, from i in steps of step. */
function usable(i: number, step: 1 | -1): number {
  const n = props.options.length;
  for (let tries = 0; tries < n; tries++, i += step) {
    const j = ((i % n) + n) % n;
    if (!props.options[j].disabled) return j;
  }
  return at.value;
}

function startingWith(letter: string): number {
  const n = props.options.length;
  for (let step = 1; step <= n; step++) {
    const i = (at.value + step) % n;
    const option = props.options[i];
    if (!option.disabled && option.label.toLowerCase().startsWith(letter.toLowerCase())) return i;
  }
  return at.value;
}

function onListKey(e: KeyboardEvent) {
  if (e.metaKey || e.ctrlKey || e.altKey) return;
  if (e.key === 'ArrowDown') at.value = usable(at.value + 1, 1);
  else if (e.key === 'ArrowUp') at.value = usable(at.value - 1, -1);
  else if (e.key === 'Home') at.value = usable(0, 1);
  else if (e.key === 'End') at.value = usable(props.options.length - 1, -1);
  else if (e.key === 'Enter' || e.key === ' ') choose(props.options[at.value]);
  else if (e.key === 'Tab') close();
  else if (e.key.length === 1) at.value = startingWith(e.key);
  else return;
  e.preventDefault();
}

watch([open, at], async () => {
  if (!open.value) return;
  await nextTick();
  list.value?.querySelector('.is-active')?.scrollIntoView({ block: 'nearest' });
});
</script>

<template>
  <span class="app-select" :class="{ 'app-select--block': block, 'app-select--inline': inline, 'words-only': small }">
    <SelectButton
      ref="trigger" :text="text ?? options[selected]?.label" :placeholder="placeholder" :aria-label="ariaLabel" :title="title" :open="open" :list="id"
      :disabled="disabled" :small="small" :inline="inline" :icon="icon" :usual="usual" @click="toggle" @keydown.down.prevent="toggle" @keydown.up.prevent="toggle"
    />
    <!-- Outside the page's boxes, so that no card or dialog cuts the list off,
         and outside a <label> around the control, which would press the button
         again for every press on an option. -->
    <Teleport to="body">
      <ul
        v-if="open" :id="id" ref="list" class="app-select__menu" role="listbox" tabindex="-1" :style="style"
        :aria-label="ariaLabel" :aria-activedescendant="`${id}-${at}`" @keydown="onListKey"
      >
        <template v-for="(option, i) in options" :key="String(option.value)">
          <li v-if="option.group && option.group !== options[i - 1]?.group" class="eyebrow app-select__group" role="presentation">{{ option.group }}</li>
          <li
            :id="`${id}-${i}`" class="app-select__opt"
            :class="{ 'is-active': i === at, 'is-disabled': option.disabled }"
            role="option" :title="option.title" :aria-selected="i === selected" :aria-disabled="option.disabled || undefined"
            @pointermove="at = i" @click="choose(option)"
          >
            <span class="app-select__text">
              {{ option.label }}
              <span v-if="option.hint" class="app-select__hint">{{ option.hint }}</span>
            </span>
            <AppIcon v-if="i === selected" class="app-select__check" name="check" :size="14" />
          </li>
        </template>
      </ul>
    </Teleport>
  </span>
</template>

<style scoped>
.app-select {
  display: inline-block;
}
.app-select--block {
  display: block;
}
/* Without the line of text that a block would put its button on. */
.app-select--inline {
  display: inline-flex;
  max-width: 100%;
}
.app-select__menu {
  z-index: var(--z-layer);
  margin: 0;
  padding: 4px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  list-style: none;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
  outline: none;
}
.app-select__opt {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 5px 8px;
  border-radius: var(--r-sm);
  cursor: pointer;
  font-size: var(--fs-base);
  color: var(--ink);
}
@media (max-width: 860px) {
  .app-select__opt {
    padding-block: 11px;
  }
}
.app-select__group {
  padding: 8px 8px 3px;
}
.app-select__hint {
  display: block;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.app-select__opt.is-active {
  background: var(--bg-active);
}
.app-select__text {
  flex: 1;
  min-width: 0;
}
.app-select__check {
  margin-top: 3px;
  color: var(--ink-3);
}
.app-select__opt.is-disabled {
  color: var(--ink-3);
  cursor: default;
}
</style>
