<script setup lang="ts">
// The page of a project, whose ID is in the address. While it is open all that it shows is of this project,
// whatever the other pages show.
import { computed, onBeforeUnmount, watch } from 'vue';
import { RouterLink, useRoute, useRouter } from 'vue-router';
import { projectIn, projectLink } from '../lib/links';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import EmptyPage from '../ui/EmptyPage.vue';
import LoadingLines from '../ui/LoadingLines.vue';
import OpenProject from './OpenProject.vue';
import { FIRST, useProjectsStore } from './projects';

const route = useRoute();
const workspace = useOpenWorkspaceStore();
const projects = useProjectsStore();
// While another page takes the place of this one, its address names no project.
const id = computed<string>((before) => (typeof route.params.project === 'string' ? projectIn(route.params.project) : before ?? FIRST));
watch(id, (is) => { projects.here = is; projects.wasOpen(is); }, { immediate: true, flush: 'sync' });
onBeforeUnmount(() => { projects.here = null; });
const project = computed(() => projects.find(id.value));
// Another workspace does not have the project.
const router = useRouter();
watch(() => workspace.id, (_, before) => { if (before && id.value) void router.replace(projectLink(FIRST)); });
</script>

<template>
  <OpenProject v-if="project" :key="`${workspace.id} ${id}`" :project="project" />
  <main v-else class="project-missing">
    <EmptyPage v-if="projects.loaded" line="Project not found"><RouterLink class="btn" :to="projectLink(FIRST)">{{ projects.find(FIRST)?.name ?? t('Open') }}</RouterLink></EmptyPage>
    <LoadingLines v-else :lines="6" />
  </main>
</template>

<style scoped>
.project-missing {
  padding: 16px 20px;
}
</style>
