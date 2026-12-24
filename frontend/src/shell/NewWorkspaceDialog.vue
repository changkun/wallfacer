<script setup lang="ts">
import AppDialog from '../ui/AppDialog.vue';
import { useUiStore } from '../stores/ui';
import NewWorkspaceForm from './NewWorkspaceForm.vue';

const ui = useUiStore();
</script>

<template>
  <AppDialog
    :open="ui.showNewWorkspace" size="wide" title="New workspace"
    description="A workspace is one or more folders with a board of their own. Agents read and change the files in them."
    @close="ui.showNewWorkspace = false"
  >
    <NewWorkspaceForm @created="ui.showNewWorkspace = false" />
  </AppDialog>
</template>
