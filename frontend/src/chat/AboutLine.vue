<script setup lang="ts">
// What the next message is about, over the field in which it is written.
import { onMounted } from 'vue';
import { useSpecStore } from '../stores/specs';
import AppSelect from '../ui/AppSelect.vue';
import { useAbout } from './about';

const props = defineProps<{ chat: string }>();
const specs = useSpecStore();
const { spec, task, choices, choose } = useAbout(() => props.chat);

onMounted(() => { if (!specs.tree.length) void specs.fetchTree(); });
</script>

<template>
  <div v-if="task" class="about">About <span class="about__name" :title="task">the prompt of “{{ task }}”</span></div>
  <div v-else-if="choices.length > 1" class="about">
    About <AppSelect small class="about__spec" :model-value="spec" :options="choices" aria-label="What the message is about" @update:model-value="choose" />
  </div>
</template>

<style scoped>
.about {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.about__name {
  overflow: hidden;
  color: var(--ink-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.about__spec {
  min-width: 0;
  max-width: 320px;
}
</style>
