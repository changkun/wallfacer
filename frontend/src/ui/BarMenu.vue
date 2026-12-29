<script setup lang="ts" generic="Id extends string">
// What else can be done with what a page shows, as a menu in the bar over it. A tight bar has
// one menu for everything, and these commands are the first in it.
import AppMenu, { type MenuItem } from './AppMenu.vue';
import { barIsTight, useBarCommands } from './bar';

const props = withDefaults(defineProps<{ items: MenuItem<Id>[]; label: string; buttonClass?: string; disabled?: boolean }>(), { buttonClass: 'icon-btn' });
const emit = defineEmits<{ select: [Id] }>();
useBarCommands(() => props.items.map((item) => ({ ...item, disabled: item.disabled || props.disabled, run: () => emit('select', item.id) })));
</script>

<template>
  <AppMenu v-if="!barIsTight" :items="items" :label="label" :button-class="buttonClass" :disabled="disabled" @select="emit('select', $event)" />
</template>
