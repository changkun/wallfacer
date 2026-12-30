<script setup lang="ts">
// What goes with the message, above the field and looking like a file that goes with it: that it is
// for a new spec, or the spec or the task that it is about, and what is open on the page and was
// attached. Each says what kind of thing it is.
import { computed, onMounted } from 'vue';
import { RouterLink, type RouteLocationRaw } from 'vue-router';
import { t } from '../i18n';
import { useSpecLink } from '../plan/useSpecLink';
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
const specLink = useSpecLink();
onMounted(() => { if (!specs.tree.length) void specs.fetchTree(); });

const KIND = { drawing: t('Drawing'), file: t('File'), note: t('Note') };
interface Part { icon: IconName; name: string; kind?: string; part?: string; to?: RouteLocationRaw; remove?: () => void }
const all = computed(() => {
  const found: Part[] = [];
  if (props.newSpec) found.push({ icon: 'plan', name: t('New spec'), remove: () => emit('old') });
  else if (task.value) found.push({ icon: 'check', name: task.value, kind: t('Task') });
  else if (spec.value) found.push({ icon: 'plan', name: nameOf(spec.value), kind: t('Spec'), to: specLink(spec.value), remove: () => choose('') });
  const { attached } = subject;
  if (attached) found.push({ icon: SUBJECT_ICON[attached.kind], name: attached.name, kind: KIND[attached.kind], part: attached.part, remove: subject.detach });
  return found;
});
</script>

<template>
  <div v-if="all.length" class="attached-list attached-list--line">
    <span v-for="{ icon, name, kind, part, to, remove } in all" :key="name + kind" class="attached" role="group" aria-label="Attached">
      <component :is="to ? RouterLink : 'span'" :to="to" class="attached__open" :class="{ reach: to }" :title="kind ? t('{0}: {1}', kind, name) : name">
        <AppIcon :name="icon" :size="14" />
        <span class="attached__name"><span v-if="kind" class="attached__more">{{ t('{0}: ', kind) }}</span>{{ name }}</span> <span v-if="part" class="attached__more">{{ part }}</span>
      </component>
      <button v-if="remove" type="button" class="icon-btn sm" :aria-label="t('Remove {0}', name)" title="Remove" @click="remove()"><AppIcon name="close" :size="12" /></button>
    </span>
  </div>
</template>
