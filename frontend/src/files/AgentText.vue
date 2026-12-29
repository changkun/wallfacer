<script setup lang="ts">
// What an agent has written. A place in a file that it names opens in Files.
import { useRouter } from 'vue-router';
import { fileLink } from '../lib/links';
import { placeIn, type Place } from '../lib/paths';
import MarkdownText from '../ui/MarkdownText.vue';

const props = defineProps<{
  text: string;
  /** The folders whose files it names. */
  folders: string[];
}>();
const router = useRouter();

const find = (named: string) => placeIn(named, props.folders);
const open = ({ path, line }: Place) => router.push(fileLink(path, line));
</script>

<template>
  <MarkdownText :text="text" :find="find" @open="open" />
</template>
