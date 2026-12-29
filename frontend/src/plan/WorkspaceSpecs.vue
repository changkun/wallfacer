<script setup lang="ts">
// Where a workspace has its specs: one row, and one for each of several repositories that is
// different.
import { computed, onMounted, ref, watch } from 'vue';
import type { Workspace } from '../api/types';
import type { SpecsChoice } from '../api/types.gen';
import { folderNames } from '../lib/paths';
import { useWorkspacesStore } from '../stores/workspaces';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import SpecsFolder from './SpecsFolder.vue';

type Patch = { specs?: SpecsChoice; specs_of?: Record<string, SpecsChoice> };
const props = defineProps<{ workspace: Workspace; busy: (key: string) => boolean }>();
const emit = defineEmits<{ save: [patch: Patch] }>();

const workspaces = useWorkspacesStore();
onMounted(() => { void workspaces.list(); }); // a chat may have written specs since

const APP = 'In the app';
const names = computed(() => folderNames(props.workspace.folders));
const alone = computed(() => props.workspace.folders.length === 1);

interface Row { repository: string; name: string; folder: string; kept: number; own: boolean }
const rowOf = (repository: string): Row => {
  const { folder, kept } = props.workspace.specs_at[repository];
  return { repository, name: alone.value ? 'Specs' : names.value.get(repository)!, folder, kept, own: repository in props.workspace.specs_of };
};
const rows = computed<Row[]>(() => {
  const all = props.workspace.folders.map(rowOf);
  if (alone.value) return all;
  const { folder } = props.workspace.specs;
  return [{ repository: '', name: 'Specs', folder, kept: 0, own: false }, ...all.filter((r) => r.own || r.kept > 0 || r.folder !== folder)];
});
const others = computed(() => props.workspace.folders.filter((f) => !rows.value.some((r) => r.repository === f)));

function itemsOf(row: Row): MenuItem[] {
  const app = { id: 'app', label: APP, checked: !row.folder };
  if (row.kept) return [app, { id: 'ask', label: 'Move to repository…', separated: true }];
  return [
    app,
    ...[...new Set(['specs', row.folder])].filter(Boolean).map((folder) => ({ id: `in ${folder}`, label: folder, checked: row.folder === folder })),
    { id: 'ask', label: 'Other folder…', checked: false },
    ...(row.own && !alone.value ? [{ id: 'follow', label: 'Use the workspace setting', separated: true }] : []),
    ...(row.repository ? [] : others.value.map((f, i) => ({ id: `own ${f}`, label: `Override for ${names.value.get(f)}`, separated: !i }))),
  ];
}

/** The row whose folder is asked for. */
const asking = ref<string | null>(null);
watch(() => props.workspace.id, () => { asking.value = null; });

function choose(row: Row, what: string) {
  if (what === 'ask') asking.value = row.repository;
  else if (what === 'follow') follow(row.repository);
  else if (what.startsWith('own ')) set(what.slice(4), props.workspace.specs.folder);
  else set(row.repository, what === 'app' ? '' : what.slice(3));
}
function set(repository: string, folder: string) {
  asking.value = null;
  emit('save', repository ? { specs_of: { ...props.workspace.specs_of, [repository]: { folder } } } : { specs: { folder } });
}
function follow(repository: string) {
  const { [repository]: _, ...rest } = props.workspace.specs_of;
  emit('save', { specs_of: rest });
}
</script>

<template>
  <div v-for="row in rows" :key="row.repository" class="row specs-row" :class="{ 'specs-row--one': !alone && row.repository }" role="group" :aria-label="row.name">
    <span class="row-main"><span class="row-title" :title="row.repository">{{ row.name }}</span></span>
    <span class="row-end">
      <AppMenu
        :label="row.name" button-class="btn quiet at-edge" :items="itemsOf(row)"
        :disabled="busy('specs') || busy('specs_of')" @select="choose(row, $event)"
      ><span :class="{ mono: row.folder }">{{ row.folder || APP }}</span> <AppIcon name="chevron-down" :size="13" /></AppMenu>
    </span>
    <SpecsFolder v-if="asking === row.repository" class="specs-row__folder" :workspace="workspace" :repository="row.repository" @close="asking = null" />
  </div>
</template>

<style scoped>
.specs-row {
  flex-wrap: wrap;
  row-gap: 8px;
}
.specs-row--one .row-title {
  padding-left: 14px;
  color: var(--ink-2);
}
.specs-row__folder {
  flex: 1 1 100%;
}
.mono {
  font-family: var(--font-mono);
  font-size: var(--fs-sm);
}
</style>
