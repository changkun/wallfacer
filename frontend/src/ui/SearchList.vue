<script setup lang="ts" generic="T extends { key: string; disabled?: boolean; group?: string }">
// A list that opens at an anchor, with a field above it that finds what is in it. The
// keys go to the field all the time, or to the list while it is short and has no field.
// What a row shows is the slot "row", what stands above the first row of a group is the
// slot "group", and the default slot takes the place of an empty list.
import { nextTick, ref, toRef, useId, watch } from 'vue';
import { isComposing } from './composing';
import { useLayer } from './layers';
import { usePlace } from './place';

const open = defineModel<boolean>('open', { required: true });
const words = defineModel<string>('words', { required: true });
const props = defineProps<{
  anchor: HTMLElement | null;
  items: T[];
  /** What the field finds, for its name and in place of a text. */
  label: string;
  placeholder: string;
  /** What the list has. */
  listLabel: string;
  /** Without the field. */
  bare?: boolean;
  /** The key of what is chosen now, where the list begins. */
  current?: string;
  /** Several can be chosen, and the list stays open; these are. */
  chosen?: string[];
  /** Its rows say more than a name. */
  wide?: boolean;
}>();
const emit = defineEmits<{ choose: [T] }>();

const at = ref(0);
const panel = ref<HTMLElement | null>(null);
const field = ref<HTMLInputElement | null>(null);
const list = ref<HTMLUListElement | null>(null);
const listId = useId();
const anchor = toRef(props, 'anchor');
const style = usePlace(anchor, panel, () => open.value, { matchWidth: true, maxHeight: 460 });
useLayer(panel, () => open.value, { modal: false, anchor, close: () => { open.value = false; }, initialFocus: () => field.value ?? list.value });

const begin = () => { at.value = Math.max(0, props.items.findIndex((item) => item.key === props.current)); };
watch(() => props.items, begin);
watch(open, () => { words.value = ''; begin(); });
watch(() => props.bare, async () => {
  await nextTick();
  (field.value ?? list.value)?.focus();
});

const heads = (i: number) => props.items[i].group && props.items[i].group !== props.items[i - 1]?.group;

function choose(item: T | undefined) {
  if (item && !item.disabled) emit('choose', item);
}

function onKeydown(e: KeyboardEvent) {
  if (isComposing(e)) return;
  const step = { ArrowDown: 1, ArrowUp: -1 }[e.key];
  if (step && props.items.length) {
    at.value = (at.value + step + props.items.length) % props.items.length;
    document.getElementById(`${listId}-${at.value}`)?.scrollIntoView({ block: 'nearest' });
  } else if (e.key === 'Enter' && !e.metaKey && !e.ctrlKey) {
    choose(props.items[at.value]);
  } else if (e.key === 'Tab') {
    open.value = false;
  } else return;
  e.preventDefault();
}
</script>

<template>
  <Teleport to="body">
    <div v-if="open" ref="panel" class="search-list" :class="{ wide, grouped: items.some((item) => item.group) }" :style="style">
      <input
        v-if="!bare" ref="field" v-model="words" type="text" class="field" :placeholder="placeholder" :aria-label="label" autocomplete="off"
        role="combobox" aria-expanded="true" :aria-controls="listId" :aria-activedescendant="items.length ? `${listId}-${at}` : undefined" @keydown="onKeydown"
      >
      <ul
        v-show="items.length" :id="listId" ref="list" role="listbox" :aria-multiselectable="!!chosen" :aria-label="listLabel" :tabindex="bare ? 0 : undefined"
        :aria-activedescendant="bare && items.length ? `${listId}-${at}` : undefined" @keydown="bare && onKeydown($event)"
      >
        <template v-for="(item, i) in items" :key="item.key">
          <li v-if="heads(i)" class="search-list__head" role="presentation"><slot name="group" :item="item">{{ item.group }}</slot></li>
          <li
            :id="`${listId}-${i}`" class="search-list__row" :class="{ at: i === at, disabled: item.disabled, apart: !item.group && items[i - 1]?.group }" :aria-disabled="item.disabled || undefined"
            role="option" :aria-selected="chosen ? chosen.includes(item.key) : current !== undefined ? item.key === current : i === at" @pointermove="at = i" @click="choose(item)"
          ><slot name="row" :item="item" /></li>
        </template>
      </ul>
      <slot />
    </div>
  </Teleport>
</template>

<style scoped>
.search-list {
  z-index: var(--z-layer);
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 6px;
  background: var(--bg-card);
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  box-shadow: var(--sh-pop);
}
.search-list.grouped {
  width: 260px;
}
.search-list.wide {
  width: 460px;
}
.search-list > ul {
  flex: 1;
  min-height: 0;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  overscroll-behavior-y: contain;
  outline: none;
  list-style: none;
}
.search-list__head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 8px 4px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.search-list__row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--touch);
  padding: 6px 8px;
  border-radius: var(--r-sm);
  font-size: var(--fs-base);
  cursor: pointer;
}
.search-list__row.apart {
  margin-top: 8px;
}
.search-list__row.disabled {
  color: var(--ink-3);
  cursor: default;
}
.search-list__row.at {
  background: var(--bg-active);
}
</style>
