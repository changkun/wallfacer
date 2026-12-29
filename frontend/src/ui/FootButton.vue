<script setup lang="ts">
// What a person does most on a list, such as "New task": on a phone a round button over its end,
// which is not there while one thing of the list is open. A wider window has it where the page puts it: the slot.
import { PHONE, useMedia } from '../lib/useSize';
import AppIcon from './AppIcon.vue';
import AtFoot from './AtFoot.vue';
import { oneThing } from './bar';
import type { IconName } from './icons';

withDefaults(defineProps<{ label: string; icon?: IconName }>(), { icon: 'add' });
defineEmits<{ press: [] }>();
const phone = useMedia(PHONE);
</script>

<template>
  <AtFoot v-if="phone && !oneThing" as="button">
    <button type="button" class="foot-button" :aria-label="label" :title="label" @click="$emit('press')"><AppIcon :name="icon" :size="22" /></button>
  </AtFoot>
  <slot v-else-if="!phone" />
</template>

<style scoped>
.foot-button {
  display: grid;
  place-items: center;
  width: 52px;
  height: 52px;
  border: none;
  border-radius: 50%;
  background: var(--ink);
  color: var(--bg);
  box-shadow: var(--sh-pop);
  cursor: pointer;
}
</style>
