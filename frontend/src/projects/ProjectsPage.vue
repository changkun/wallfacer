<script setup lang="ts">
// The projects as a page: the list of a phone, which has no sidebar, and in every window the way
// to those that are closed.
import { ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { projectLink } from '../lib/links';
import { PHONE, useMedia } from '../lib/useSize';
import AppIcon from '../ui/AppIcon.vue';
import FootButton from '../ui/FootButton.vue';
import PageFrame from '../ui/PageFrame.vue';
import ProjectList from './ProjectList.vue';
import ProjectRow from './ProjectRow.vue';
import { FIRST, useProjectsStore } from './projects';

const route = useRoute();
const projects = useProjectsStore();
const add = () => { projects.editing = {}; };
// A list with one row says nothing, but a phone has the way to the other pages there.
const router = useRouter();
const phone = useMedia(PHONE);
watch(() => projects.loaded && !projects.several && !phone.value, (alone) => { if (alone) void router.replace(projectLink(FIRST)); }, { immediate: true });

const showClosed = ref(false);
watch(() => route.query.closed, (asked) => { showClosed.value = !!asked; }, { immediate: true });
</script>

<template>
  <PageFrame width="column">
    <template #actions>
      <FootButton label="New project" @press="add">
        <button type="button" class="btn quiet" aria-label="New project" @click="add"><AppIcon name="add" :size="14" /> <span class="topbar__word">New</span></button>
      </FootButton>
    </template>
    <div class="projects">
      <ProjectList />
      <section v-if="projects.closed.length" class="projects__closed">
        <button type="button" class="nav-btn" :aria-expanded="showClosed" @click="showClosed = !showClosed">
          <span class="nav-ico"><AppIcon :name="showClosed ? 'chevron-down' : 'chevron-right'" :size="18" /></span>
          <span class="nav-label">Closed <span class="count">{{ projects.closed.length }}</span></span>
        </button>
        <ul v-if="showClosed"><ProjectRow v-for="project in projects.closed" :key="project.id" :row="{ project, current: false }" /></ul>
      </section>
    </div>
  </PageFrame>
</template>

<style scoped>
/* The tiles stand at the edge of the page, and the ground of a row reaches past them. A name is what
   the page is about, and not a way beside it as in the sidebar. */
.projects {
  margin-inline: calc(-1 * var(--row-reach));
}
.projects__closed {
  margin-top: 16px;
}
.projects a {
  color: var(--ink);
}
.projects__closed > ul {
  display: flex;
  flex-direction: column;
  gap: 2px;
  margin: 2px 0 0;
  padding: 0;
  list-style: none;
}
</style>
