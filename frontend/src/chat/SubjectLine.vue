<script setup lang="ts">
// What goes with the message, in the line under the field: that it is for a new spec, or the
// spec or the prompt that it is about, and what is open on the page and was attached.
import { computed, onMounted } from 'vue';
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import { useSpecLink } from '../plan/useSpecLink';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import { useAbout } from './about';
import { useSubjectStore } from './subject';

const props = defineProps<{ chat: string; /** The message is for a new spec, whatever the chat is about. */ newSpec: boolean }>();
const emit = defineEmits<{ /** It is an ordinary message again. */ old: [] }>();
const specs = useSpecStore();
const { spec, task, nameOf, choose } = useAbout(() => props.chat);
const subject = useSubjectStore();
const specLink = useSpecLink();
onMounted(() => { if (!specs.tree.length) void specs.fetchTree(); });

const KIND = { drawing: 'Drawing', file: 'File', note: 'Note' };
interface Part { name: string; kind?: string; part?: string; to?: RouteLocationRaw; remove?: () => void }
const all = computed(() => {
  const found: Part[] = [];
  if (props.newSpec) found.push({ name: 'New spec', remove: () => emit('old') });
  else if (task.value) found.push({ name: `Prompt of “${task.value}”` });
  else if (spec.value) found.push({ name: nameOf(spec.value), kind: 'Spec', to: specLink(spec.value), remove: () => choose('') });
  const { attached } = subject;
  if (attached) found.push({ name: attached.name, kind: KIND[attached.kind], part: attached.part, remove: subject.detach });
  return found;
});
</script>

<template>
  <span v-for="{ name, kind, part, to, remove } in all" :key="name + kind" class="subject" role="group" aria-label="Attached">
    <component :is="to ? RouterLink : 'span'" :to="to" class="subject__name" :title="kind ? `${kind}: ${name}` : name">{{ name }}</component>
    <span v-if="part" class="subject__part">{{ part }}</span>
    <button v-if="remove" type="button" class="icon-btn sm" :aria-label="`Remove ${name}`" title="Remove" @click="remove()"><AppIcon name="close" :size="12" /></button>
  </span>
</template>

<style scoped>
.subject {
  display: flex;
  align-items: center;
  gap: 2px;
  min-width: 0;
  max-width: 100%;
}
.subject__name {
  min-width: 0;
  max-width: 320px;
  overflow: hidden;
  line-height: max(20px, var(--touch));
  color: inherit;
  text-decoration: none;
  text-overflow: ellipsis;
  white-space: nowrap;
}
a.subject__name:hover {
  color: var(--ink);
}
.subject__part {
  flex: none;
  margin-left: 6px;
}
</style>
