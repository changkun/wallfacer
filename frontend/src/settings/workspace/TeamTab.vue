<script setup lang="ts">
// Whose a workspace is, who else sees its board, and the rules that hold in it.
import { computed } from 'vue';
import type { Workspace } from '../../api/types';
import { useRulesStore } from '../../rules/rules';
import { useWorkspacesStore } from '../../stores/workspaces';
import TeamSettings from '../../team/TeamSettings.vue';
import { useSaving } from './saving';
import WorkspaceRules from './WorkspaceRules.vue';

const props = defineProps<{ workspace: Workspace }>();
const workspaces = useWorkspacesStore();
const rules = useRulesStore();
const { save, busy } = useSaving(() => props.workspace);
/** Whether it is on screen: only of that one the board and the rules are known. */
const open = computed(() => workspaces.isActive(props.workspace.id));
</script>

<template>
  <TeamSettings :workspace="workspace" :open="open" :busy="busy" @save="save" />
  <WorkspaceRules v-if="open && rules.here" :of="rules.here" />
</template>
