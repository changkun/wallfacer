<script setup lang="ts">
// Copies a text and says so on the button itself, where the person looks.
import { onBeforeUnmount, ref } from 'vue';
import AppIcon from './AppIcon.vue';
import { useToastStore } from './toast';

const props = defineProps<{
  text: string;
  /** What is copied, as in "Copy the prompt". */
  label: string;
  /** Shows the word beside the icon. */
  word?: boolean;
}>();
const toasts = useToastStore();
const copied = ref(false);
let calm: ReturnType<typeof setTimeout> | undefined;
onBeforeUnmount(() => clearTimeout(calm));

async function copy() {
  try {
    await navigator.clipboard.writeText(props.text);
  } catch {
    toasts.push('The browser does not let the page copy. Select the text and copy it yourself.', { kind: 'error' });
    return;
  }
  copied.value = true;
  clearTimeout(calm);
  calm = setTimeout(() => { copied.value = false; }, 1500);
}
</script>

<template>
  <button type="button" :class="word ? 'btn sm ghost' : 'icon-btn sm'" :aria-label="copied ? 'Copied' : label" :title="label" @click="copy">
    <AppIcon :name="copied ? 'check' : 'copy'" :size="12" /><template v-if="word">{{ copied ? 'Copied' : 'Copy' }}</template>
  </button>
</template>
