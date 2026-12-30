<script setup lang="ts">
// Shows the tools of a text, or puts them away. A press leaves the cursor in the text.
import AppIcon from '../AppIcon.vue';

defineProps<{ on: boolean }>();
defineEmits<{ press: [] }>();
</script>

<template>
  <button
    type="button" class="icon-btn sm" :class="{ on }" aria-label="Formatting" :aria-pressed="on" :title="on ? t('Hide formatting') : t('Show formatting')"
    @mousedown.prevent @click="$emit('press')"
  ><AppIcon name="text-style" :size="16" /></button>
</template>
