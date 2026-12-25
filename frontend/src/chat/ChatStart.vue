<script setup lang="ts">
// Below the field of an empty chat: what chats are often used for. A press
// writes the beginning of the message.
import { computed } from 'vue';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import type { IconName } from '../ui/icons';

const emit = defineEmits<{ begin: [text: string] }>();

const specs = useSpecStore();
const WAYS: { label: string; icon: IconName; command: string; onSpec?: boolean }[] = [
  { label: 'Draft a spec', icon: 'edit', command: '/create' },
  { label: 'Break a spec down', icon: 'branch', command: '/break-down', onSpec: true },
  { label: 'Dispatch a spec', icon: 'board', command: '/dispatch', onSpec: true },
];
const ways = computed(() => WAYS.filter((w) => !w.onSpec || specs.tree.length));
</script>

<template>
  <div class="start">
    <button v-for="way in ways" :key="way.command" type="button" class="btn quiet block" @click="emit('begin', `${way.command} `)">
      <AppIcon :name="way.icon" :size="14" /> {{ way.label }} <span class="start__command">{{ way.command }}</span>
    </button>
  </div>
</template>

<style scoped>
.start {
  display: flex;
  flex-direction: column;
  gap: 1px;
}
.start__command {
  margin-left: auto;
  font-weight: 400;
  color: var(--ink-3);
}
</style>
