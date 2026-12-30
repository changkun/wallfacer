<script setup lang="ts">
// What the agent has that does a task without any of its own: the model of the task, and the
// instructions that the folders of the workspace keep for agents. Each leads to where it is
// changed. In a list of settings, as rows of it.
import { computed } from 'vue';
import { loadFileNames, placesOf } from '../files/fileNames';
import { fileLink, SETTINGS_MODELS } from '../lib/links';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';
import { NO_MODEL } from './agentForm';

const workspace = useOpenWorkspaceStore();
const names = useResource(async (signal) => (workspace.id ? loadFileNames(signal) : []), { reloadOn: [() => workspace.id] });

/** At the top of a folder, where the programs that run agents look for them. */
const INSTRUCTIONS = /^[^/]+\/(AGENTS|CLAUDE)\.md$/;
const files = computed(() => (names.data.value ?? []).filter((name) => INSTRUCTIONS.test(name)).flatMap((name) => placesOf(name, workspace.folders).map(({ path }) => ({
  path, label: workspace.folders.length > 1 ? name : name.slice(name.indexOf('/') + 1),
}))));
</script>

<template>
  <RouterLink class="row clickable" :to="SETTINGS_MODELS" :aria-current="undefined">
    <span class="row-main row-title">Model</span>
    <span class="row-end work-source__value">{{ NO_MODEL }} <AppIcon name="chevron-right" :size="13" /></span>
  </RouterLink>
  <LoadState :of="names" failed="The instructions could not be loaded." :lines="1">
    <div class="row">
      <span class="row-main row-title" title="AGENTS.md or CLAUDE.md in your folders">Instructions</span>
      <span class="row-end work-source__value">
        <template v-if="!files.length">None</template>
        <RouterLink v-for="file in files" :key="file.path" class="reach link" :to="fileLink(file.path)">{{ file.label }}</RouterLink>
      </span>
    </div>
  </LoadState>
</template>

<style scoped>
.work-source__value {
  flex-wrap: wrap;
  justify-content: flex-end;
  color: var(--ink-3);
}
</style>
