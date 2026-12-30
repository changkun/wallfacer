<script lang="ts">
export interface ListedFile {
  id: string;
  name: string;
  size: number;
  /** Where the server has it, if it does. */
  href?: string;
  picture: boolean;
  /** What is unusual about it, in place of its size, and the reason. */
  note?: { text: string; title: string };
}
</script>

<script setup lang="ts">
// Files beside a text, each with its name and size, and a picture with a small view
// of itself. A press on one opens it beside the console.
import { reactive } from 'vue';
import { bytes } from '../lib/format';
import AppIcon from './AppIcon.vue';

defineProps<{
  files: ListedFile[];
  label: string;
  /** Each of them can be taken away. */
  removable?: boolean;
  /** The names of those that are on their way to the server. */
  coming?: string[];
}>();
const emit = defineEmits<{ remove: [id: string] }>();

// A picture that the browser cannot draw is a file like any other.
const undrawn = reactive(new Set<string>());
</script>

<template>
  <ul v-if="files.length || coming?.length" class="attached-list" :aria-label="label">
    <li v-for="file in files" :key="file.id" class="attached">
      <component :is="file.href ? 'a' : 'span'" class="attached__open" :class="{ reach: file.href }" v-bind="file.href ? { href: file.href, target: '_blank', rel: 'noopener', title: t('Open {0}', file.name) } : {}">
        <img v-if="file.href && file.picture && !undrawn.has(file.id)" :src="file.href" alt="" loading="lazy" @error="undrawn.add(file.id)">
        <AppIcon v-else name="file" :size="14" />
        <span class="attached__name">{{ file.name }}</span>
        <span class="attached__more" :title="file.note?.title">{{ file.note?.text ?? bytes(file.size) }}</span>
      </component>
      <button v-if="removable" type="button" class="icon-btn sm" :aria-label="t('Remove {0}', file.name)" title="Remove" @click="emit('remove', file.id)"><AppIcon name="close" :size="12" /></button>
    </li>
    <li v-for="(name, i) in coming" :key="`${i}:${name}`" class="attached">
      <span class="attached__open"><AppIcon name="spinner" :size="14" /><span class="attached__name">{{ name }}</span></span>
    </li>
  </ul>
</template>

<style scoped>
.attached-list {
  margin: 0;
  padding: 0;
  list-style: none;
}
</style>
