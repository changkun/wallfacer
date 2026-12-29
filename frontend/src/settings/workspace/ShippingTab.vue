<script setup lang="ts">
// How the finished work of a workspace is merged and released, and what a person looks at first.
import type { Workspace } from '../../api/types';
import WorkspaceReview from '../../shell/WorkspaceReview.vue';
import WorkspaceShipping from '../../shipping/WorkspaceShipping.vue';
import { useWorkspacesStore } from '../../stores/workspaces';
import { useSaving } from './saving';

const props = defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();
const { save, busy } = useSaving(() => props.workspace);
</script>

<template>
  <div><WorkspaceShipping :workspace="workspace" :open="workspaces.isActive(workspace.id)" @save="save" /></div>
  <WorkspaceReview :workspace="workspace" :busy="busy" @save="save" />
</template>
