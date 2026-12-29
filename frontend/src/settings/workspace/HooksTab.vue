<script setup lang="ts">
// The commands of a workspace: those that run at the moments of a task, and the one that starts
// its app for a preview.
import type { Workspace } from '../../api/types';
import WorkspaceHooks from '../../hooks/WorkspaceHooks.vue';
import { useWorkspacesStore } from '../../stores/workspaces';
import WorkspacePrograms from './WorkspacePrograms.vue';

defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();
</script>

<template>
  <WorkspaceHooks :workspace="workspace" :asks="workspaces.isActive(workspace.id)" :save="(change) => workspaces.update(workspace.id, change)" />
  <WorkspacePrograms :workspace="workspace" :save="(programs) => workspaces.update(workspace.id, { programs })" />
</template>
