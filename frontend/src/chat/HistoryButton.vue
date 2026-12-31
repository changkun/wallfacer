<script setup lang="ts">
// The way from the open chat to the list of the others and back. A tight bar has it in its menu.
import { t } from '../i18n';
import AppIcon from '../ui/AppIcon.vue';
import { barIsTight, useBarCommands } from '../ui/bar';

const props = defineProps<{ /** The list is shown now. */ on: boolean }>();
const emit = defineEmits<{ press: [] }>();
useBarCommands(() => [{ id: 'history', label: t('History'), icon: 'history', checked: props.on || undefined, run: () => emit('press') }]);
</script>

<template>
  <button v-if="!barIsTight" type="button" class="icon-btn" :class="{ on }" aria-label="History" title="History" :aria-pressed="on" @click="emit('press')"><AppIcon name="history" /></button>
</template>
