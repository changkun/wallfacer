<script setup lang="ts">
// The commands of a workspace: those that run at the moments of a task, and the one that starts
// its app for a preview.
import { computed } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import type { Workspace } from '../../api/types';
import WorkspaceHooks from '../../hooks/WorkspaceHooks.vue';
import { useWorkspacesStore } from '../../stores/workspaces';
import WorkspacePrograms from './WorkspacePrograms.vue';

defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();
const route = useRoute();
const router = useRouter();
/** The repository whose file is open, which a notice and a task that waits link to. */
const read = computed({
  get: () => String(route.query.repository ?? ''),
  set: (folder) => { void router.replace({ path: route.path, query: { ...route.query, repository: folder || undefined } }); },
});
</script>

<template>
  <WorkspaceHooks v-model:read="read" :workspace="workspace" :asks="workspaces.isActive(workspace.id)" :save="(change) => workspaces.update(workspace.id, change)" />
  <WorkspacePrograms :workspace="workspace" :save="(programs) => workspaces.update(workspace.id, { programs })" />
</template>
