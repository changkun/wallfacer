<script setup lang="ts">
// The beginning of a chat: a question, and things that chats are often used for.
import { computed } from 'vue';
import { useSpecStore } from '../stores/specs';
import AppIcon from '../ui/AppIcon.vue';
import BrandMark from '../ui/BrandMark.vue';
import type { IconName } from '../ui/icons';

defineProps<{ title: string; hint?: string }>();
const emit = defineEmits<{ begin: [text: string] }>();

const specs = useSpecStore();
const WAYS: { label: string; icon: IconName; text: string; onSpec?: boolean }[] = [
  { label: 'Draft a spec', icon: 'edit', text: '/create ' },
  { label: 'Break a spec down', icon: 'branch', text: '/break-down ', onSpec: true },
  { label: 'Dispatch a spec', icon: 'send', text: '/dispatch', onSpec: true },
];
const ways = computed(() => WAYS.filter((w) => !w.onSpec || specs.tree.length));
</script>

<template>
  <div class="start">
    <BrandMark :size="32" />
    <p class="start__title">{{ title }}</p>
    <p v-if="hint" class="start__hint">{{ hint }}</p>
    <div class="start__ways">
      <button v-for="way in ways" :key="way.label" type="button" class="btn sm ghost" @click="emit('begin', way.text)"><AppIcon :name="way.icon" :size="13" /> {{ way.label }}</button>
    </div>
  </div>
</template>

<style scoped>
.start {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
  padding: 16px 0 20px;
  text-align: center;
}
.start__title {
  margin: 0;
  font-size: var(--fs-2xl);
  font-weight: 600;
  letter-spacing: -0.02em;
}
.start__hint {
  max-width: 46ch;
  margin: 0;
  color: var(--ink-3);
}
.start__ways {
  display: flex;
  flex-wrap: wrap;
  justify-content: center;
  gap: 6px;
}
</style>
