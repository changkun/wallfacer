<script setup lang="ts">
// What one agent of a hook has answered.
import { fromServer } from '../../i18n';
import MarkdownText from '../../ui/MarkdownText.vue';
import { useFollowedText } from '../../ui/followedText';

const props = defineProps<{ path: string; /** The agent has not answered, and the text is why: a sentence of the server. */ failed?: boolean }>();
const { text, error } = useFollowedText(() => props.path, () => props.path, Infinity);
</script>

<template>
  <p v-if="error" class="answer__error" role="alert">The answer could not be loaded. {{ error }}</p>
  <MarkdownText v-else :text="failed ? fromServer(text) : text" />
</template>

<style scoped>
.answer__error {
  margin: 0;
  color: var(--err-ink);
}
</style>
