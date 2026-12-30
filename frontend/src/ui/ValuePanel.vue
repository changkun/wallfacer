<script setup lang="ts">
// Shows a value, and opens a panel with the fields that set it: a row of a sheet, or a word
// among the buttons of a field.
import { computed, ref } from 'vue';
import AppIcon from './AppIcon.vue';
import AppPanel from './AppPanel.vue';
import SelectButton from './SelectButton.vue';

const open = defineModel<boolean>('open', { default: false });
defineProps<{
  label: string;
  /** The value in words, or '' for none. */
  text: string;
  /** Among the buttons of a field, which has no room for its name. */
  words?: boolean;
  /** Less of the value, for a phone, where the panel has all of it. */
  short?: string;
  title?: string;
  disabled?: boolean;
}>();

const trigger = ref<InstanceType<typeof SelectButton> | null>(null);
const word = ref<HTMLElement | null>(null);
const anchor = computed(() => word.value ?? trigger.value?.anchor ?? null);
</script>

<template>
  <button
    v-if="words" ref="word" type="button" class="btn quiet value-word" :class="{ on: open }" :disabled="disabled" aria-haspopup="dialog" :aria-expanded="open"
    :aria-label="text ? `${label}: ${text}` : label" :title="title ?? label" @click="open = !open"
  ><span class="value-word__all" :class="{ 'value-word__all--long': short }">{{ text }}</span><span v-if="short" class="value-word__short" aria-hidden="true">{{ short }}</span> <AppIcon name="chevron-down" :size="14" /></button>
  <SelectButton
    v-else ref="trigger" :row="label" opens="dialog" :text="text" placeholder="None" :open="open" :disabled="disabled"
    :aria-label="text ? `${label}: ${text}` : label" :title="title" @click="open = !open"
  />
  <AppPanel v-model:open="open" :anchor="anchor" :label="label"><slot /></AppPanel>
</template>

<style scoped>
.value-word {
  flex: 0 1 auto;
  min-width: 0;
  max-width: 220px;
}
.value-word > span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.value-word__short {
  display: none;
}
@media (max-width: 860px) {
  .value-word__all--long {
    display: none;
  }
  .value-word__short {
    display: inline;
  }
}
</style>
