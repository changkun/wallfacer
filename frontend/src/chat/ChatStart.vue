<script setup lang="ts">
// Above the field of an empty chat: ways to begin that fit what is there. A press asks the
// agent, or begins the message when it needs words of the person. Once there is a message
// they are gone. Without a model that is ready there is nobody to ask.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import type { ChatStart } from '../api/types';
import { fromServer } from '../i18n';
import { SETTINGS_MODELS } from '../lib/links';
import { someReady } from '../models/models';
import { call } from '../stores/call';
import { useConfigStore } from '../stores/config';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

const props = defineProps<{ /** The spec that the chat is about, or ''. */ spec: string; /** Somebody writes already. */ writing: boolean }>();
const emit = defineEmits<{ begin: [text: string]; send: [text: string] }>();

const ICON: Record<string, IconName> = {
  review: 'review', explain: 'docs', 'find-bug': 'search', next: 'plan', begin: 'add', create: 'edit',
  dispatch: 'board', 'break-down': 'branch', summarize: 'notes', 'review-impl': 'check', refine: 'refresh',
};
const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const ready = computed(() => someReady(config.server));
const starts = useResource(
  (signal) => call('GET /agent/starts', { query: { spec: props.spec || undefined }, signal }),
  { reloadOn: [() => props.spec], forgetOn: [() => workspace.id] },
);
function press({ command }: ChatStart) {
  if (command.needs_text) emit('begin', `/${command.name} `);
  else emit('send', `/${command.name}`);
}
</script>

<template>
  <div class="start">
    <p v-if="!ready" class="start__model">
      No model connected.
      <RouterLink class="btn sm" :to="SETTINGS_MODELS">Connect</RouterLink>
    </p>
    <LoadState v-else-if="!writing" :of="starts" :lines="3" failed="The suggestions could not be loaded." #="{ value }">
      <button v-for="start in value" :key="start.command.name" type="button" class="btn quiet block" @click="press(start)">
        <AppIcon :name="ICON[start.command.name] ?? 'chat'" :size="14" /> {{ fromServer(start.command.label) }}
        <span v-if="start.files" class="start__files">{{ tn(start.files, '{0} file', '{0} files') }}</span>
      </button>
    </LoadState>
  </div>
</template>

<style scoped>
.start {
  display: flex;
  flex-direction: column;
  gap: 2px;
}
/* The marks stand in line with the one of the field, and the words with its text. */
.start :deep(.btn.block) {
  gap: 15px;
}
@media (max-width: 860px) {
  .start :deep(.btn.block) {
    gap: 19px;
  }
}
.start__model {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 0;
  padding: 0 8px;
  color: var(--ink-2);
}
.start__files {
  margin-left: auto;
  font-weight: 400;
  color: var(--ink-3);
}
</style>
