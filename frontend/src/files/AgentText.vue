<script setup lang="ts">
// What an agent has written. A page that it made, and a place in a file, open in Files.
import { useRouter } from 'vue-router';
import { fileLink } from '../lib/links';
import { placeIn, type Place } from '../lib/paths';
import MarkdownText from '../ui/MarkdownText.vue';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { usePagesIn } from './pages';

const props = defineProps<{
  text: string;
  /** The folders whose files can be opened. */
  folders?: string[];
  /** The agent is still writing it. */
  growing?: boolean;
}>();
const router = useRouter();
const workspace = useOpenWorkspaceStore();

const page = usePagesIn(() => props.text);
const find = (named: string) => page(named) ?? placeIn(named, props.folders ? [...props.folders, ...workspace.specFolders] : []);
const open = ({ path, line }: Place) => router.push(fileLink(path, line));
</script>

<template>
  <MarkdownText :text="text" :growing="growing" :find="find" @open="open" />
</template>
