<script setup lang="ts">
// Opens the editor of the system prompts. The texts are read each time it is
// opened, and not before.
import SystemPromptsEditor from './SystemPromptsEditor.vue';

const open = defineModel<boolean>({ required: true });
</script>

<template>
  <SystemPromptsEditor v-if="open" @close="open = false" />
</template>
