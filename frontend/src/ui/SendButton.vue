<script setup lang="ts">
// The button that sends what is in a field. Its label says what a press does, where the field does
// not say it. It is a grey mark until there is something to send, so that a field at rest is one
// calm line. A press leaves the keyboard of a phone where it is.
import AppIcon from './AppIcon.vue';

withDefaults(defineProps<{ label: string; /** Why it cannot be pressed, or its keys. */ title?: string; busy?: boolean; disabled?: boolean; type?: 'button' | 'submit' }>(), { title: undefined, type: 'button' });
</script>

<template>
  <button :type="type" class="icon-btn send-button" :class="{ solid: !disabled }" :aria-label="label" :title="title ?? label" :disabled="disabled || busy" @mousedown.prevent>
    <AppIcon :name="busy ? 'spinner' : 'send'" :size="17" />
  </button>
</template>
