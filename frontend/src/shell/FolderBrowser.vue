<script setup lang="ts">
// The folders of the server's machine, to add some of them to a workspace.
import { computed, ref } from 'vue';
import { api } from '../api/client';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useAction } from '../ui/action';
import { useDialogStore } from '../ui/dialog';
import { useResource } from '../ui/resource';
import { basename } from '../lib/workspaceName';
import { parentOf, trail } from '../lib/paths';

const props = defineProps<{ added: string[]; busy?: boolean }>();
const emit = defineEmits<{ add: [path: string] }>();

interface Folder { name: string; path: string; is_git_repo: boolean }

// Where to look; '' is the person's home, which the server names in its answer.
const wanted = ref('');
const typed = ref('');
const filter = ref('');
const showHidden = ref(false);

const listing = useResource(async (signal) => {
  const query = new URLSearchParams({ path: wanted.value });
  const got = await api<{ path: string; entries: Folder[] | null }>('GET', `/api/workspaces/browse?${query}`, undefined, signal);
  typed.value = got.path;
  return got;
}, { reloadOn: [wanted] });

const here = computed(() => listing.data.value?.path ?? '');
const shown = computed(() => {
  const text = filter.value.trim().toLowerCase();
  return (listing.data.value?.entries ?? []).filter((f) =>
    (showHidden.value || !f.name.startsWith('.')) && f.name.toLowerCase().includes(text));
});
const isAdded = (path: string) => props.added.includes(path);

function go(path: string) {
  filter.value = '';
  if (path === wanted.value) void listing.reload();
  else wanted.value = path;
}

const dialog = useDialogStore();
const renaming = useAction(async (folder: Folder, name: string) => {
  await api('POST', '/api/workspaces/rename', { path: folder.path, name });
  await listing.reload();
}, { failed: 'The folder was not renamed.' });
async function rename(folder: Folder) {
  const name = (await dialog.prompt({ title: 'Rename the folder', message: folder.path, initial: folder.name, confirmLabel: 'Rename' }))?.trim();
  if (name && name !== folder.name) await renaming.run(folder, name);
}
</script>

<template>
  <div class="folder-browser">
    <form class="folder-path" @submit.prevent="go(typed.trim())">
      <input v-model="typed" class="field mono" type="text" aria-label="Path of a folder" placeholder="/path/to/a/folder" autocomplete="off" spellcheck="false">
      <button type="submit" class="btn sm ghost">Go</button>
    </form>

    <LoadState :of="listing" failed="The folder could not be read.">
      <div class="folder-here">
        <button v-if="parentOf(here)" type="button" class="icon-btn sm" title="To the folder above" aria-label="To the folder above" @click="go(parentOf(here))">
          <AppIcon name="up" :size="14" />
        </button>
        <nav aria-label="Folders above">
          <button v-for="step in trail(here)" :key="step.path" type="button" :aria-current="step.path === here || undefined" @click="go(step.path)">{{ step.label }}</button>
        </nav>
        <button type="button" class="btn sm ghost" :disabled="busy || isAdded(here)" @click="emit('add', here)">
          {{ isAdded(here) ? 'Added' : `Add ${basename(here)}` }}
        </button>
      </div>
      <div class="folder-tools">
        <input v-model="filter" class="field" type="search" placeholder="Filter" aria-label="Filter the subfolders" autocomplete="off">
        <label><input v-model="showHidden" type="checkbox"> Hidden folders</label>
      </div>
      <ul>
        <li v-for="f in shown" :key="f.path">
          <button type="button" class="folder-open" :title="`Look into ${f.path}`" @click="go(f.path)">
            <AppIcon name="folder" :size="14" /><span>{{ f.name }}</span>
            <span v-if="f.is_git_repo" class="pill pill-neutral">git</span>
          </button>
          <button type="button" class="icon-btn sm" title="Rename" :aria-label="`Rename ${f.name}`" @click="rename(f)">
            <AppIcon name="edit" :size="13" />
          </button>
          <button type="button" class="btn sm ghost" :aria-label="`Add ${f.name}`" :disabled="busy || isAdded(f.path)" @click="emit('add', f.path)">
            {{ isAdded(f.path) ? 'Added' : 'Add' }}
          </button>
        </li>
        <li v-if="!shown.length" class="folder-none">{{ filter ? 'No subfolder of that name' : 'No subfolders' }}</li>
      </ul>
    </LoadState>
  </div>
</template>

<style scoped>
.folder-browser {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px;
  border: 1px solid var(--rule);
  border-radius: var(--r-lg);
  background: var(--bg-sunk);
}
.folder-path,
.folder-here,
.folder-tools {
  display: flex;
  align-items: center;
  gap: 8px;
}
.folder-browser .field {
  background: var(--bg-card);
}
.folder-here nav {
  display: flex;
  flex: 1;
  flex-wrap: wrap;
  min-width: 0;
}
.folder-here nav button {
  padding: 2px 5px;
  border: none;
  border-radius: var(--r-xs);
  background: none;
  color: var(--ink-3);
  font: 500 var(--fs-10) / 1.5 var(--font-mono);
  cursor: pointer;
}
.folder-here nav button:hover {
  background: var(--bg-card);
}
.folder-here nav button[aria-current] {
  color: var(--ink);
  font-weight: 600;
}
.folder-tools label {
  display: flex;
  align-items: center;
  gap: 5px;
  flex: none;
  font-size: 12px;
  color: var(--ink-2);
}
.folder-browser ul {
  height: 240px;
  margin: 0;
  padding: 0;
  overflow-y: auto;
  list-style: none;
}
.folder-browser li {
  display: flex;
  align-items: center;
  gap: 4px;
  min-height: 32px;
}
.folder-open {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 0;
  height: 30px;
  padding: 0 8px;
  border: none;
  border-radius: var(--r-sm);
  background: none;
  color: var(--ink);
  font: inherit;
  text-align: left;
  cursor: pointer;
}
.folder-open:hover {
  background: var(--bg-card);
}
.folder-open > svg {
  color: var(--ink-3);
}
.folder-open > span:first-of-type {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.folder-none {
  padding: 0 8px;
  color: var(--ink-3);
}
</style>
