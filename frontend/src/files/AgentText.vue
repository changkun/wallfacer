<script setup lang="ts">
// What an agent has written. An artifact and a place in a file that it names open with a press.
import { placeIn } from '../lib/paths';
import MarkdownText from '../ui/MarkdownText.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useOpenNamed } from './openNamed';
import { usePagesIn } from './pages';

const props = defineProps<{
  text: string;
  /** The folders whose files can be opened. */
  folders?: string[];
}>();
const workspace = useOpenWorkspaceStore();

const page = usePagesIn(() => props.text);
const find = (named: string) => page(named) ?? placeIn(named, props.folders ? [...props.folders, ...workspace.specFolders] : []);
const open = useOpenNamed();
</script>

<template>
  <MarkdownText :text="text" :find="find" @open="open" />
</template>
