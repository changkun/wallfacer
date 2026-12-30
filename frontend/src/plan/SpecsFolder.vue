<script setup lang="ts">
// The folder of a repository for its specs, to choose or to move the specs of the app there.
import { computed, onMounted, ref } from 'vue';
import { ApiError } from '../api/client';
import type { Workspace } from '../api/types';
import { t } from '../i18n';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';

const props = defineProps<{ workspace: Workspace; /** Empty for those that have no folder of their own. */ repository: string }>();
const emit = defineEmits<{ close: [] }>();

const workspaces = useWorkspacesStore();
const kept = computed(() => props.workspace.specs_at[props.repository]?.kept ?? 0);
const moves = kept.value > 0;
const folder = ref(moves ? 'specs' : (props.workspace.specs_at[props.repository] ?? props.workspace.specs).folder);
/** The files in the repository that the move would write over. */
const taken = ref<string[]>([]);

const saving = useAction(async () => {
  const { id, specs_of } = props.workspace;
  if (moves) return workspaces.moveSpecs(id, props.repository, folder.value).catch((e: unknown) => {
    if (e instanceof ApiError && Array.isArray(e.details.files)) taken.value = e.details.files as string[];
    throw e;
  });
  const choice = { folder: folder.value };
  return workspaces.update(id, props.repository ? { specs_of: { ...specs_of, [props.repository]: choice } } : { specs: choice });
}, { failed: moves ? t('The specs were not moved.') : t('The folder was not saved.'), inline: true });

async function save() {
  taken.value = [];
  if (await saving.run()) emit('close');
}

const field = ref<HTMLInputElement | null>(null);
onMounted(() => field.value?.select());
</script>

<template>
  <form class="specs-folder" :aria-label="moves ? t('Move specs to repository') : t('Specs folder')" @submit.prevent="save" @keydown.esc.stop="emit('close')">
    <input ref="field" v-model="folder" class="field" type="text" aria-label="Folder" placeholder="docs/specs" autocomplete="off" spellcheck="false">
    <span class="specs-folder__do">
      <button type="button" class="btn quiet" @click="emit('close')">Cancel</button>
      <button type="submit" class="btn" :disabled="saving.busy() || !folder.trim()">{{ moves ? tn(kept, 'Move {0} spec', 'Move {0} specs') : t('Save') }}</button>
    </span>
    <div v-if="saving.error.value" class="specs-folder__error" role="alert">
      {{ saving.error.value }}
      <ul v-if="taken.length">
        <li v-for="file in taken.slice(0, 5)" :key="file">{{ file }}</li>
        <li v-if="taken.length > 5">{{ t('{0} more', taken.length - 5) }}</li>
      </ul>
    </div>
  </form>
</template>

<style scoped>
.specs-folder {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
}
.field {
  flex: 1 1 160px;
  min-width: 0;
}
/* Where they do not fit beside the field, they go under it together, at its end. */
.specs-folder__do {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-left: auto;
}
.specs-folder__error {
  flex: 1 1 100%;
  color: var(--err-ink);
}
.specs-folder__error ul {
  margin: 4px 0 0;
  padding: 0;
  list-style: none;
  color: var(--ink-2);
}
</style>
