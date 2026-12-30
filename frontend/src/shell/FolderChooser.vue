<script setup lang="ts">
// A field for the path of a folder, and a button that opens the folder window of the system.
import { computed } from 'vue';
import AppIcon from '../ui/AppIcon.vue';
import { useWorkspacesStore } from '../stores/workspaces';
import { useFolderChoice } from './useFolderChoice';

const props = withDefaults(defineProps<{
  /** What the button for the window says. Without it there is only the field. */
  label?: string;
  /** What the button beside the field says. */
  verb: string;
  /** What did not happen when it fails. */
  failed: string;
  use: (path: string) => Promise<unknown>;
  /** A path as it could be written. */
  example?: string;
  /** In the row of a card: the field and the buttons in one line, without words over them. */
  inRow?: boolean;
}>(), { label: undefined, example: '~/projects/my-app' });

const workspaces = useWorkspacesStore();
const { typed, field, choose, enter, busy, error } = useFolderChoice(async (path) => {
  await props.use(path);
  typed.value = '';
}, props.failed);
const window = computed(() => workspaces.folderWindow && !!props.label);
defineExpose({ focus: () => field.value?.focus() });
</script>

<template>
  <form class="folder-chooser" :class="{ 'folder-chooser--row': inRow }" @submit.prevent="enter">
    <button v-if="window && !inRow" type="button" class="btn ghost" :disabled="busy()" @click="choose">
      <AppIcon name="folder" :size="14" /> {{ label }}
    </button>
    <label class="folder-chooser-path">
      <span v-if="!inRow" role="status">{{ window ? t('Or enter a path') : t('Enter the path of a folder') }}</span>
      <span class="folder-chooser-line">
        <input
          ref="field" v-model="typed" class="field" type="text" :placeholder="example" :aria-label="inRow ? t('Folder path') : undefined" :aria-invalid="error !== ''"
          autocomplete="off" autocapitalize="off" spellcheck="false"
        >
        <button type="submit" class="btn ghost" :disabled="!typed.trim() || busy('path')">{{ verb }}</button>
        <button v-if="window && inRow" type="button" class="btn quiet" :disabled="busy()" @click="choose">{{ label }}</button>
      </span>
    </label>
    <p v-if="error" class="folder-chooser-error" role="alert">{{ error }}</p>
  </form>
</template>

<style scoped>
.folder-chooser {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
}
.folder-chooser-path {
  display: flex;
  flex-direction: column;
  gap: 6px;
  width: 100%;
  color: var(--ink-2);
}
.folder-chooser-line {
  display: flex;
  align-items: center;
  gap: 8px;
}
.folder-chooser--row {
  flex: 1;
  min-width: 0;
  gap: 6px;
}
.folder-chooser-error {
  margin: 0;
  color: var(--err-ink);
}
</style>
