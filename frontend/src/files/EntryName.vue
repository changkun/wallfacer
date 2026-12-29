<script setup lang="ts">
// The name of the open file or folder in the bar, where no tab has it, and the field in its
// place while it is renamed.
import { ref } from 'vue';
import { usePageHeading } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import RenameField from '../ui/RenameField.vue';
import { useEntries } from './entries';
import type { Entry } from './fileTree';

defineProps<{ of: Entry }>();
const emit = defineEmits<{ renamed: [path: string] }>();
const entries = useEntries();
const renaming = ref(false);
defineExpose({ rename: () => { renaming.value = true; } });
usePageHeading(() => true);
</script>

<template>
  <InBar place="beside">
    <RenameField
      v-if="renaming" :name="of.name" :file="!of.isFolder" label="New name" failed="The name was not changed."
      :rename="async (to) => emit('renamed', await entries.rename(of, to))" @done="renaming = false"
    />
    <h1 v-else class="entry-name" :title="of.path">{{ of.name }}</h1>
  </InBar>
</template>

<style scoped>
.entry-name {
  min-width: 0;
  margin: 0;
  overflow: hidden;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
  text-overflow: ellipsis;
  white-space: nowrap;
}
</style>
