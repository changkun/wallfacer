<script setup lang="ts">
// How finished work gets to a release, and what this page is connected to.
import { computed } from 'vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useWorkspacesStore } from '../stores/workspaces';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import LogoMark from '../ui/LogoMark.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import type { changeOf, Offer, Patch } from './choices';
import { PROBLEM, type Repository } from './facts';
import WorkspaceShipping from './WorkspaceShipping.vue';

const props = defineProps<{ repositories: Repository[]; /** How many sources of errors are connected. */ sources: number; /** The suggestion that is on the page already. */ above?: Offer }>();
defineEmits<{ sources: [] }>();
const draft = defineModel<Patch | null>('draft', { required: true });

const open = useOpenWorkspaceStore();
const workspaces = useWorkspacesStore();
const workspace = computed(() => open.state?.workspace);
const saving = useAction((change: ReturnType<typeof changeOf>) => workspaces.update(open.id, change), { failed: 'The change was not saved.' });

const onGitHub = computed(() => props.repositories.filter((r) => r.url));
const problem = computed(() => onGitHub.value.find((r) => r.problem && r.problem !== 'not_read')?.problem);
</script>

<template>
  <WorkspaceShipping v-if="workspace" v-model:draft="draft" :workspace="workspace" open :above="above" @save="saving.run" />
  <SettingsCard class="setup__connections" title="Connections" bare>
    <div v-if="onGitHub.length" class="row">
      <LogoMark name="github" plain :size="20" />
      <div class="row-main"><span class="row-title">GitHub</span><span class="row-help">{{ problem ? PROBLEM[problem] : 'Checks, pull requests and deployments' }}</span></div>
      <div class="row-end"><RouterLink class="btn quiet" :class="{ lead: problem }" to="/settings?tab=github">{{ problem === 'not_connected' || problem === 'connection_ended' ? 'Connect…' : 'Settings' }}</RouterLink></div>
    </div>
    <div class="row">
      <AppIcon class="setup__errors" name="warning" :size="20" />
      <div class="row-main"><span class="row-title">Error sources</span><span class="row-help">Errors in production, from a URL, Sentry or a command</span></div>
      <div class="row-end"><button type="button" class="btn quiet" @click="$emit('sources')">{{ sources ? 'Sources…' : 'Set up…' }}</button></div>
    </div>
  </SettingsCard>
</template>

<style scoped>
.setup__connections {
  margin-top: 28px;
}
.setup__errors {
  color: var(--hue-5);
}
</style>
