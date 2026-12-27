<script setup lang="ts">
// Below the field of an empty chat: ways to begin that fit what is there. A press asks the
// agent, or begins the message when it needs words of the person. Without a model that is
// ready there is nobody to ask.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { api } from '../api/client';
import type { ChatStart } from '../api/types';
import { plural } from '../lib/format';
import { someReady } from '../models/models';
import { useConfigStore } from '../stores/config';
import { inWorkspace, useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';
import LoadState from '../ui/LoadState.vue';
import { useResource } from '../ui/resource';

const props = defineProps<{ /** The spec that the chat is about, or ''. */ spec: string }>();
const emit = defineEmits<{ begin: [text: string]; send: [text: string] }>();

const ICON: Record<string, IconName> = {
  review: 'review', explain: 'docs', 'find-bug': 'search', next: 'plan', begin: 'add', create: 'edit',
  dispatch: 'board', 'break-down': 'branch', summarize: 'notes', 'review-impl': 'check', refine: 'refresh',
};
const config = useConfigStore();
const workspace = useOpenWorkspaceStore();
const ready = computed(() => someReady(config.server));
const starts = useResource(
  (signal) => api<ChatStart[]>('GET', inWorkspace(`/agent/starts${props.spec ? `?spec=${encodeURIComponent(props.spec)}` : ''}`), undefined, signal),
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
      Agents need a model.
      <RouterLink class="btn sm" :to="{ path: '/settings', query: { tab: 'models' } }">Connect one</RouterLink>
    </p>
    <LoadState v-else :of="starts" :lines="3" failed="What fits here could not be found out." #="{ value }">
      <button v-for="start in value" :key="start.command.name" type="button" class="btn quiet block" @click="press(start)">
        <AppIcon :name="ICON[start.command.name] ?? 'chat'" :size="14" /> {{ start.command.label }}
        <span v-if="start.files" class="start__files">{{ plural(start.files, 'file') }}</span>
      </button>
    </LoadState>
  </div>
</template>

<style scoped>
/* The room of the four that there are at most, so that the field stays where it is. */
.start {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-height: calc(4 * var(--h-control) + 3px);
}
.start__model {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 0;
  color: var(--ink-2);
}
.start__files {
  margin-left: auto;
  font-weight: 400;
  color: var(--ink-3);
}
</style>
