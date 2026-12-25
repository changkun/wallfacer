<script setup lang="ts" generic="T extends string | number">
// Chooses one value from a list. The value keeps its type, so a number stays a
// number. For a list of commands, use AppMenu.
import { computed, nextTick, ref, useId, watch } from 'vue';
import AppIcon from './AppIcon.vue';
import { useLayer } from './layers';
import { usePlace } from './place';

interface Option<V> {
  value: V;
  label: string;
  /** A second line, such as why the option cannot be chosen. */
  hint?: string;
  disabled?: boolean;
}

const props = withDefaults(defineProps<{
  modelValue: T;
  options: Option<T>[];
  ariaLabel?: string;
  title?: string;
  /** Shown when no option has the value. */
  placeholder?: string;
  disabled?: boolean;
  /** Fills the width of its container. */
  block?: boolean;
  /** Without a frame, for the content of a page: words and an arrow. */
  small?: boolean;
}>(), { ariaLabel: 'Select', placeholder: 'Select…', block: false });
const emit = defineEmits<{ 'update:modelValue': [T] }>();

const open = ref(false);
const trigger = ref<HTMLButtonElement | null>(null);
const list = ref<HTMLElement | null>(null);
const at = ref(0);
const id = useId();

const selected = computed(() => props.options.findIndex((o) => o.value === props.modelValue));
const style = usePlace(trigger, list, () => open.value, { matchWidth: true });
useLayer(list, () => open.value, { modal: false, anchor: trigger, close, initialFocus: () => list.value });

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
  list.value?.children[at.value]?.scrollIntoView({ block: 'nearest' });
});
</script>

<template>
  <span class="app-select" :class="{ 'app-select--block': block, 'app-select--small': small }">
    <button
      ref="trigger" type="button" class="app-select__trigger" role="combobox"
      :aria-label="ariaLabel" :title="title" aria-haspopup="listbox" :aria-expanded="open"
      :aria-controls="open ? id : undefined" :disabled="disabled"
      @click="toggle" @keydown.down.prevent="toggle" @keydown.up.prevent="toggle"
    >
      <span class="app-select__value" :class="{ 'app-select__value--placeholder': selected < 0 }">
        {{ options[selected]?.label ?? placeholder }}
      </span>
      <AppIcon class="app-select__caret" name="chevron-down" :size="14" />
    </button>
    <!-- Outside the page's boxes, so that no card or dialog cuts the list off,
         and outside a <label> around the control, which would press the button
         again for every press on an option. -->
    <Teleport to="body">
      <ul
        v-if="open" :id="id" ref="list" class="app-select__menu" role="listbox" tabindex="-1" :style="style"
        :aria-label="ariaLabel" :aria-activedescendant="`${id}-${at}`" @keydown="onListKey"
      >
        <li
          v-for="(option, i) in options" :id="`${id}-${i}`" :key="String(option.value)" class="app-select__opt"
          :class="{ 'is-active': i === at, 'is-disabled': option.disabled }"
          role="option" :aria-selected="i === selected" :aria-disabled="option.disabled || undefined"
          @pointermove="at = i" @click="choose(option)"
        >
          <span class="app-select__text">
            {{ option.label }}
            <span v-if="option.hint" class="app-select__hint">{{ option.hint }}</span>
          </span>
          <AppIcon v-if="i === selected" class="app-select__check" name="check" :size="14" />
        </li>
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
.app-select__trigger {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  width: 100%;
  min-height: var(--h-control);
  background: var(--bg-card);
  border: 1px solid var(--rule-2);
  color: var(--ink);
  border-radius: var(--r-sm);
  padding: 3px 9px;
  font: inherit;
  font-size: var(--fs-base);
  cursor: pointer;
  text-align: left;
  transition: border-color var(--dur-hover), background var(--dur-hover);
}
.app-select--small > .app-select__trigger {
  gap: 4px;
  min-height: var(--h-control-sm);
  padding: 1px 6px 1px 8px;
  border-color: transparent;
  background: none;
  color: var(--ink-2);
  font-size: var(--fs-sm);
}
.app-select__trigger:hover {
  border-color: color-mix(in srgb, var(--ink) 22%, transparent);
}
.app-select--small > .app-select__trigger:is(:hover, [aria-expanded='true']) {
  border-color: transparent;
  background: var(--bg-hover);
  color: var(--ink);
}
.app-select__trigger:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}
.app-select__value {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.app-select__value--placeholder {
  color: var(--ink-3);
}
.app-select__caret {
  flex-shrink: 0;
  margin-left: auto;
  color: var(--ink-3);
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
