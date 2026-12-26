<script setup lang="ts">
// A button that opens the folder window of the system, and a field for the path
// of a folder.
import AppIcon from '../ui/AppIcon.vue';
import { useWorkspacesStore } from '../stores/workspaces';
import { useFolderChoice } from './useFolderChoice';

const props = withDefaults(defineProps<{
  /** What the button says. */
  label: string;
  /** What the button beside the field says. */
  verb: string;
  /** What did not happen when it fails. */
  failed: string;
  use: (path: string) => Promise<unknown>;
  /** Shows the button as the first thing to do on the page. */
  primary?: boolean;
  /** A path as it could be written. */
  example?: string;
}>(), { example: '~/projects/my-app' });

const workspaces = useWorkspacesStore();
const { typed, field, choose, enter, busy, error } = useFolderChoice(async (path) => {
  await props.use(path);
  typed.value = '';
}, props.failed);
</script>

<template>
  <form class="folder-chooser" @submit.prevent="enter">
    <button v-if="workspaces.folderWindow" type="button" class="btn" :class="{ lg: primary, ghost: !primary }" :disabled="busy()" @click="choose">
      <AppIcon name="folder" :size="14" /> {{ label }}
    </button>
    <label class="folder-chooser-path">
      <span role="status">{{ workspaces.folderWindow ? 'Or enter its path' : 'The folder window of the system cannot be opened here. Enter the path of the folder.' }}</span>
      <span class="folder-chooser-line">
        <input
          ref="field" v-model="typed" class="field" type="text" :placeholder="example" :aria-invalid="error !== ''"
          autocomplete="off" autocapitalize="off" spellcheck="false"
        >
        <button type="submit" class="btn" :class="{ ghost: workspaces.folderWindow || !primary }" :disabled="!typed.trim() || busy('path')">{{ verb }}</button>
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
.folder-chooser-error {
  margin: 0;
  color: var(--err-ink);
}
</style>
