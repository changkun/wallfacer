<script setup lang="ts">
// What goes with the message, above the tools of the field: that it is for a new spec, or the
// spec or the prompt that it is about, and what is open on the page and was attached.
import { computed, onMounted } from 'vue';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import { useAbout } from './about';
import { SUBJECT_ICON, useSubjectStore } from './subject';

const props = defineProps<{ chat: string; /** The message is for a new spec, whatever the chat is about. */ newSpec: boolean }>();
const emit = defineEmits<{ /** It is an ordinary message again. */ old: [] }>();
const specs = useSpecStore();
const { spec, task, nameOf, choose } = useAbout(() => props.chat);
const subject = useSubjectStore();
onMounted(() => { if (!specs.tree.length) void specs.fetchTree(); });

interface Chip { icon: IconName; name: string; part?: string; remove?: () => void }
const chips = computed(() => {
  const all: Chip[] = [];
  if (props.newSpec) all.push({ icon: 'plan', name: 'New spec', remove: () => emit('old') });
  else if (task.value) all.push({ icon: 'board', name: `Prompt of “${task.value}”` });
  else if (spec.value) all.push({ icon: 'plan', name: nameOf(spec.value), remove: () => choose('') });
  const { attached } = subject;
  if (attached) all.push({ icon: SUBJECT_ICON[attached.kind], name: attached.name, part: attached.part, remove: subject.detach });
  return all;
});
</script>

<template>
  <div v-if="chips.length" class="subject">
    <span v-for="{ icon, name, part, remove } in chips" :key="icon + name" class="subject__chip" role="group" aria-label="Attached">
      <AppIcon :name="icon" :size="14" />
      <span class="subject__name" :title="name">{{ name }}</span>
      <span v-if="part" class="subject__part">{{ part }}</span>
      <button v-if="remove" type="button" class="icon-btn sm" :aria-label="`Remove ${name}`" title="Remove" @click="remove()"><AppIcon name="close" :size="12" /></button>
    </span>
  </div>
</template>

<style scoped>
.subject {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px;
  min-width: 0;
  padding: 2px 12px 8px;
}
.subject__chip {
  display: flex;
  align-items: center;
  gap: 7px;
  box-sizing: border-box;
  min-width: 0;
  max-width: 100%;
  height: 28px;
  padding: 0 2px 0 8px;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
  background: var(--bg-card);
  color: var(--ink-2);
  font-size: var(--fs-sm);
}
.subject__chip > svg {
  flex: none;
}
.subject__name {
  min-width: 0;
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.subject__name:last-child {
  padding-right: 8px;
}
.subject__part {
  flex: none;
  color: var(--ink-3);
}
</style>
