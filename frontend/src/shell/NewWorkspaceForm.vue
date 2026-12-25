<script setup lang="ts">
// Sets up a workspace: its folders and a name. The workspace is opened as soon
// as it exists.
import { computed, ref } from 'vue';
import { useAction } from '../ui/action';
import { workspaceLabel } from '../lib/workspaceName';
import { useWorkspacesStore } from '../stores/workspaces';
import WorkspaceFolders from './WorkspaceFolders.vue';

const emit = defineEmits<{ created: [] }>();

const workspaces = useWorkspacesStore();
const folders = ref<string[]>([]);
const name = ref('');
const suggested = computed(() => (folders.value.length ? workspaceLabel('', folders.value) : ''));

// Kept when only opening it fails, so that a second try makes no second workspace.
let made: { id: string; folders: string } | null = null;
const creation = useAction(async () => {
  const key = folders.value.join('\n');
  if (made?.folders !== key) {
    const { id } = await workspaces.create(name.value.trim() || suggested.value, folders.value);
    made = { id, folders: key };
  }
  await workspaces.activate(made!.id);
  emit('created');
}, { failed: 'The workspace was not created.', inline: true });
</script>

<template>
  <form class="new-workspace" @submit.prevent="creation.run()">
    <WorkspaceFolders
      :folders="folders" :busy="creation.busy()"
      @add="folders.push($event)" @remove="folders = folders.filter((f) => f !== $event)"
    />
    <label v-if="folders.length" class="new-workspace-name">
      <span>Name</span>
      <input v-model="name" class="field" type="text" :placeholder="suggested" autocomplete="off">
    </label>
    <p v-if="creation.error.value" class="new-workspace-error" role="alert">{{ creation.error.value }}</p>
    <div class="new-workspace-foot">
      <button type="submit" class="btn" :disabled="!folders.length || creation.busy()">
        {{ creation.busy() ? 'Creating…' : 'Create the workspace' }}
      </button>
    </div>
  </form>
</template>

<style scoped>
.new-workspace {
  display: flex;
  flex-direction: column;
  gap: 14px;
}
.new-workspace-name {
  display: flex;
  align-items: center;
  gap: 12px;
}
.new-workspace-name > span {
  font-weight: 500;
}
.new-workspace-error {
  margin: 0;
  color: var(--err-ink);
}
.new-workspace-foot {
  display: flex;
  justify-content: flex-end;
}
</style>
