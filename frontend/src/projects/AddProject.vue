<script setup lang="ts">
// The + at the projects. It makes one; once some are closed, the way to them is here as well.
import { computed } from 'vue';
import { useRouter } from 'vue-router';
import { t } from '../i18n';
import { CLOSED_PROJECTS } from '../lib/links';
import AppIcon from '../ui/AppIcon.vue';
import AppMenu, { type MenuItem } from '../ui/AppMenu.vue';
import { useProjectsStore } from './projects';

defineProps<{ buttonClass: string; size?: number }>();
const router = useRouter();
const projects = useProjectsStore();

const add = () => { projects.editing = {}; };
const items = computed<MenuItem<'new' | 'closed'>[]>(() => [{ id: 'new', label: t('New project…'), icon: 'add' }, { id: 'closed', label: t('Closed'), icon: 'archive' }]);
const choose = (id: 'new' | 'closed') => (id === 'new' ? add() : router.push(CLOSED_PROJECTS));
</script>

<template>
  <AppMenu v-if="projects.closed.length" :items="items" label="New project" icon="add" :button-class="buttonClass" @select="choose" />
  <button v-else type="button" :class="buttonClass" aria-label="New project" title="New project" @click="add"><AppIcon name="add" :size="size" /></button>
</template>
