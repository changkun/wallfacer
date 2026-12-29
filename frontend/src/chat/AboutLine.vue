<script setup lang="ts">
// What the next message is about, among the tools of the field. A spec that was chosen is
// above them, see SubjectLine.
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
  <div v-if="task" class="about"><span class="about__word">About</span> <span class="about__name" :title="task">the prompt of “{{ task }}”</span></div>
  <div v-else-if="!spec && choices.length > 1" class="about">
    <span class="about__word">About</span> <AppSelect small class="about__spec" :model-value="spec" :options="choices" aria-label="What the message is about" @update:model-value="choose" />
  </div>
</template>

<style scoped>
.about {
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.about__word {
  margin-left: 4px;
}
.about__name {
  margin-left: 2px;
  overflow: hidden;
  color: var(--ink-2);
  text-overflow: ellipsis;
  white-space: nowrap;
}
.about__spec {
  min-width: 0;
  max-width: 260px;
}
/* In the window the room is for the name. */
@container (max-width: 480px) {
  .about__word {
    display: none;
  }
}
</style>
