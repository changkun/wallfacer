<script setup lang="ts">
// The specs of one folder as a tree. Arrow keys move in it, Enter opens a spec,
// and Space selects one that can be dispatched.
import { computed, nextTick, ref, watch } from 'vue';
import type { SpecProgress, SpecStaleCandidate } from '../api/types';
import { plural } from '../lib/format';
import type { Spec } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import { nameOf, statusOf } from './specStatus';
import { isArchived, type TreeRow } from './tree';

const props = defineProps<{
  /** Names the tree. */
  label: string;
  rows: TreeRow[];
  progress: Record<string, SpecProgress>;
  staleOf: (spec: Spec) => SpecStaleCandidate | undefined;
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
  const blocked = spec.blocked_by?.length ?? 0;
  return `${nameOf(spec)}\n${statusOf(spec).label}${blocked ? `, depends on ${plural(blocked, 'open spec')} without a task` : ''}`;
};
</script>

<template>
  <ul ref="tree" class="tree" role="tree" :aria-label="label" aria-multiselectable="true">
    <template v-for="row in rows" :key="row.key">
      <li v-if="row.archive" class="tree__archive" role="none">Archived</li>
      <li
        class="tree__row" role="treeitem" :data-key="row.key"
        :class="{ 'tree__row--track': !row.spec, 'is-current': row.key === current, 'is-archived': row.spec && isArchived(row.spec) }"
        :aria-level="row.level" :aria-expanded="row.open ?? undefined" :aria-current="row.key === current ? 'page' : undefined"
        :aria-selected="row.spec?.dispatchable ? selected.has(row.key) : undefined"
        :tabindex="row.key === active ? 0 : -1" :style="{ '--level': Math.max(0, row.level - 2) }"
        :title="row.spec ? describe(row.spec) : undefined" @click="act(row)" @keydown="onKey($event, row)"
      >
        <span class="tree__fold" :class="{ 'is-open': row.open }" @click.stop="row.open === null ? act(row) : emit('toggle', row.key)">
          <AppIcon v-if="row.open !== null" name="chevron-right" :size="12" />
        </span>
        <template v-if="row.spec">
          <input
            v-if="row.spec.dispatchable" type="checkbox" class="tree__check" tabindex="-1" :checked="selected.has(row.key)"
            :aria-label="`Select “${row.label}” to dispatch it`" @click.stop.prevent="emit('select', row, $event.shiftKey)"
          >
          <span class="tree__mark" aria-hidden="true">
            <AppIcon v-if="isArchived(row.spec)" name="archive" :size="12" />
            <span v-else class="tree__dot" :class="`tree__dot--${statusOf(row.spec).tone}`" />
          </span>
          <span class="tree__name">{{ row.label }}</span>
          <span class="tree__status">{{ statusOf(row.spec).label }}</span>
          <AppIcon v-if="staleOf(row.spec)" class="tree__stale" name="warning" :size="13" role="img" aria-hidden="false" aria-label="May be stale" />
          <span v-if="!row.spec.is_leaf && progress[row.spec.path]?.Total" class="tree__count" :title="`${progress[row.spec.path].Complete} of ${plural(progress[row.spec.path].Total, 'spec')} complete`">{{ progress[row.spec.path].Complete }}/{{ progress[row.spec.path].Total }}</span>
        </template>
        <template v-else>
          <span class="tree__name">{{ row.label }}</span>
          <span class="tree__count">{{ row.count }}</span>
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
  gap: 6px;
  min-height: 28px;
  padding: 0 8px 0 calc(4px + var(--level) * 14px);
  border: 1px solid transparent;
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
  background: var(--bg-card);
  border-color: var(--rule);
  color: var(--ink);
  font-weight: 500;
}
.tree__row.is-archived {
  color: var(--ink-3);
}
.tree__row--track {
  margin-top: 4px;
  color: var(--ink);
  font-weight: 600;
}
.tree__fold {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  align-self: stretch;
  color: var(--ink-3);
}
.tree__fold svg {
  transition: transform var(--dur-hover) var(--ease-fluid);
}
.tree__fold.is-open svg {
  transform: rotate(90deg);
}
.tree__check {
  flex: none;
  margin: 0;
  accent-color: var(--accent);
}
:root[data-theme='dark'] .tree__check {
  color-scheme: dark;
}
/* A dot has the color of the status, and an archived spec has the archive box. */
.tree__mark {
  flex: none;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 12px;
}
.tree__archive {
  margin: 6px 0 2px 27px;
  padding-top: 6px;
  border-top: 1px solid var(--rule);
  font-size: 12px;
  color: var(--ink-3);
}
.tree__dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--ink-4);
}
.tree__dot--run {
  background: var(--run);
}
.tree__dot--warn {
  background: var(--warn);
}
.tree__dot--ok {
  background: var(--ok);
}
.tree__dot--err {
  background: var(--err);
}
.tree__name {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
/* The dot says it to the eye, this to a screen reader. */
.tree__status {
  position: absolute;
  width: 1px;
  height: 1px;
  overflow: hidden;
  clip-path: inset(50%);
}
.tree__stale {
  flex: none;
  color: var(--warn);
}
.tree__count {
  flex: none;
  font-size: var(--fs-10);
  font-weight: 400;
  font-variant-numeric: tabular-nums;
  color: var(--ink-3);
}
</style>
