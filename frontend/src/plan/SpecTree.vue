<script setup lang="ts">
// The rows of specs as a tree, one line for each: its name, and its marks at the end. Arrow keys
// move in it, Enter opens a spec, and Space selects one that can be dispatched.
import { computed, nextTick, ref, watch } from 'vue';
import { tn } from '../i18n';
import type { Spec } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import GroupHead from '../ui/GroupHead.vue';
import SpecMarks from './SpecMarks.vue';
import { nameOf, statusOf } from './specStatus';
import { isArchived, type TreeRow } from './tree';
import type { Property } from './view';

const props = defineProps<{
  /** Names the tree. */
  label: string;
  rows: TreeRow[];
  /** What is shown of each spec. */
  shown: readonly Property[];
  /** The key of the row whose spec is open. */
  current: string;
  selected: ReadonlySet<string>;
}>();
const emit = defineEmits<{
  open: [spec: Spec];
  toggle: [key: string];
  /** With range, everything from the row selected last up to this one. */
  select: [row: TreeRow, range: boolean];
}>();

const tree = ref<HTMLElement | null>(null);
// The one row that Tab reaches: where the arrows were last, else what is open.
const at = ref('');
const active = computed(() => [at.value, props.current].find((key) => props.rows.some((r) => r.key === key)) ?? props.rows[0]?.key);
const element = (key: string) => [...tree.value?.querySelectorAll<HTMLElement>('[role="treeitem"]') ?? []].find((el) => el.dataset.key === key);

async function move(row: TreeRow | undefined) {
  if (!row) return;
  at.value = row.key;
  await nextTick();
  element(row.key)?.focus();
}

watch(() => props.current, async (key) => {
  at.value = key;
  await nextTick();
  element(key)?.scrollIntoView?.({ block: 'nearest' });
}, { immediate: true });

function act(row: TreeRow) {
  at.value = row.key;
  if (row.spec) emit('open', row.spec);
  else emit('toggle', row.key);
}

function onKey(e: KeyboardEvent, row: TreeRow) {
  const { rows } = props;
  const i = rows.indexOf(row);
  const keys: Record<string, () => unknown> = {
    ArrowDown: () => move(rows[i + 1]),
    ArrowUp: () => move(rows[i - 1]),
    Home: () => move(rows[0]),
    End: () => move(rows.at(-1)),
    ArrowRight: () => (row.open === false ? emit('toggle', row.key) : row.open && move(rows[i + 1])),
    ArrowLeft: () => (row.open ? emit('toggle', row.key) : move(rows.find((r) => r.key === row.parent))),
    Enter: () => act(row),
    ' ': () => (row.spec?.dispatchable ? emit('select', row, e.shiftKey) : act(row)),
  };
  if (!(e.key in keys) || e.metaKey || e.ctrlKey || e.altKey) return;
  e.preventDefault();
  void keys[e.key]();
}

const describe = (spec: Spec) => {
  const blocked = spec.blocked_by.length;
  const { label } = statusOf(spec);
  return `${nameOf(spec)}\n${blocked ? tn(blocked, '{1}, depends on {0} open spec not dispatched', '{1}, depends on {0} open specs not dispatched', label) : label}`;
};
</script>

<template>
  <ul ref="tree" class="tree" role="tree" :aria-label="label" aria-multiselectable="true">
    <template v-for="row in rows" :key="row.key">
      <li
        class="tree__row" role="treeitem" :data-key="row.key"
        :class="{ 'tree__row--group': row.group, 'is-current': row.key === current, 'is-archived': row.spec && isArchived(row.spec) }"
        :aria-level="row.level" :aria-expanded="row.open ?? undefined" :aria-current="row.key === current ? 'page' : undefined"
        :aria-selected="row.spec?.dispatchable ? selected.has(row.key) : undefined"
        :tabindex="row.key === active ? 0 : -1" :style="{ '--level': Math.max(0, row.level - 2) }"
        :title="row.spec ? `${describe(row.spec)}\n${row.spec.path}` : row.label" @click="act(row)" @keydown="onKey($event, row)"
      >
        <span class="tree__lead">
          <span v-if="row.open !== null" class="tree__fold" :class="{ 'is-open': row.open }" @click.stop="emit('toggle', row.key)"><AppIcon name="chevron-right" :size="14" /></span>
          <span v-if="row.spec?.dispatchable" class="tree__box" @click.stop="emit('select', row, $event.shiftKey)">
            <input type="checkbox" tabindex="-1" :checked="selected.has(row.key)" :aria-label="t('Select “{0}” to dispatch it', row.label)">
          </span>
        </span>
        <GroupHead v-if="row.group" :of="row.group" :filtered="false" tag="span" />
        <template v-else-if="row.spec">
          <span class="tree__name">{{ row.label }}</span>
          <SpecMarks :spec="row.spec" :shown="shown" />
        </template>
      </li>
    </template>
  </ul>
</template>

<style scoped>
.tree {
  margin: 0;
  padding: 0;
  list-style: none;
}
.tree__row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: var(--h-control);
  padding: 0 8px 0 calc(8px + var(--level) * 14px);
  border: none;
  border-radius: var(--r-sm);
  color: var(--ink-2);
  font-size: var(--fs-base);
  cursor: pointer;
  user-select: none;
}
.tree__row:hover {
  background: var(--bg-hover);
}
.tree__row.is-current {
  background: var(--bg-active);
  color: var(--ink);
}
.tree__row.is-archived {
  color: var(--ink-3);
}
.tree__row:not(.tree__row--group) + .tree__row--group {
  margin-top: 8px;
}
/* Before the name: the arrow of what has rows below it, and the box of what can be dispatched. */
.tree__lead {
  flex: none;
  display: flex;
  align-items: center;
  gap: 5px;
  align-self: stretch;
  min-width: 14px;
}
/* The arrow is easier to hit than it is wide. */
.tree__fold {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  align-self: stretch;
  width: 22px;
  margin: 0 -4px;
  color: var(--ink-3);
}
.tree__fold svg {
  transition: transform var(--dur-hover) var(--ease-fluid);
}
.tree__fold.is-open svg {
  transform: rotate(90deg);
}
/* So is the box. */
.tree__box {
  display: flex;
  align-items: center;
  align-self: stretch;
  margin: 0 -6px 0 -8px;
  padding: 0 6px 0 8px;
}
.tree__fold + .tree__box {
  margin-left: 0;
  padding-left: 0;
}
.tree__box > input {
  width: 14px;
  height: 14px;
  margin: 0;
}
.tree__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
