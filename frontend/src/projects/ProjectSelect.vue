<script setup lang="ts">
// Chooses a project of the workspace.
import { computed } from 'vue';
import AppSelect from '../ui/AppSelect.vue';
import { choicesOf, useProjectsStore } from './projects';

const chosen = defineModel<string>({ required: true });
defineProps<{ small?: boolean; disabled?: boolean; /** A row of a sheet. */ row?: boolean }>();

const projects = useProjectsStore();
const options = computed(() => choicesOf(projects.all, chosen.value));
</script>

<template>
  <AppSelect
    v-model="chosen" :options="options" aria-label="Project" :small="small" :disabled="disabled"
    :row="row"
  />
</template>
