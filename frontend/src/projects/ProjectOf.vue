<script setup lang="ts">
// The project that something belongs to, which can be another one.
import { computed } from 'vue';
import { t } from '../i18n';
import { useAction } from '../ui/action';
import { useProjectsStore, type Work } from './projects';
import ProjectSelect from './ProjectSelect.vue';

const props = defineProps<{ project?: string; work: Work }>();
const emit = defineEmits<{ moved: [project: string] }>();

const projects = useProjectsStore();
const moving = useAction(async (to: string) => {
  await projects.take(to, props.work);
  emit('moved', to);
}, { failed: t('The project was not changed.') });
const now = computed({ get: () => props.project ?? '', set: (to) => { void moving.run(to); } });
</script>

<template>
  <ProjectSelect v-model="now" class="project-of" small :disabled="moving.busy()" />
</template>

<style scoped>
/* Its name stands in line with the text around it, and the button reaches out of the line. */
.project-of {
  margin: -5px 0 -5px -9px;
}
.project-of :deep(.select-button) {
  color: inherit;
  font-size: inherit;
}
</style>
