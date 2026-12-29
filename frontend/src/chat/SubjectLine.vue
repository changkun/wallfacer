<script setup lang="ts">
// What goes with the message, above the tools of the field: that it is for a new spec, or the
// spec it is about, which can be changed here, and what is open on the page, attached or offered.
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import { useAbout } from './about';
import { SUBJECT_ICON, useSubjectStore } from './subject';

const props = defineProps<{ chat: string; /** The message is for a new spec, whatever the chat is about. */ newSpec?: boolean }>();
const emit = defineEmits<{ /** It is an ordinary message again. */ old: [] }>();
const { spec, choices, choose } = useAbout(() => props.chat);
const subject = useSubjectStore();
</script>

<template>
  <div v-if="newSpec || spec || subject.here" class="subject">
    <span v-if="newSpec" class="subject__chip" role="group" aria-label="New spec">
      <AppIcon name="plan" :size="14" />
      <span class="subject__name">New spec</span>
      <button type="button" class="icon-btn sm" aria-label="Remove New spec" title="Remove" @click="emit('old')"><AppIcon name="close" :size="12" /></button>
    </span>
    <span v-else-if="spec" class="subject__chip" role="group" aria-label="Attached">
      <AppIcon name="plan" :size="14" />
      <AppSelect small class="subject__spec" :model-value="spec" :options="choices" aria-label="Context of the message" @update:model-value="choose" />
      <button type="button" class="icon-btn sm" aria-label="Remove spec" title="Remove" @click="choose('')"><AppIcon name="close" :size="12" /></button>
    </span>
    <span v-if="subject.attached" class="subject__chip" role="group" aria-label="Attached">
      <AppIcon :name="SUBJECT_ICON[subject.attached.kind]" :size="14" />
      <span class="subject__name" :title="subject.attached.name">{{ subject.attached.name }}</span>
      <span v-if="subject.attached.part" class="subject__part">{{ subject.attached.part }}</span>
      <button type="button" class="icon-btn sm" :aria-label="`Remove ${subject.attached.name}`" title="Remove" @click="subject.detach()"><AppIcon name="close" :size="12" /></button>
    </span>
    <button v-else-if="subject.here" type="button" class="btn quiet subject__offer" :title="subject.here.name" @click="subject.attach()"><AppIcon name="attach" :size="13" /> Attach {{ subject.here.kind }}</button>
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
.subject__spec {
  min-width: 0;
  max-width: 260px;
  margin: 0 -4px 0 -7px;
}
.subject__part {
  flex: none;
  color: var(--ink-3);
}
.subject__offer {
  height: 28px;
  padding: 0 7px;
  color: var(--ink-3);
}
</style>
