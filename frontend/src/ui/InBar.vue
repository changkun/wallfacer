<script setup lang="ts">
// Puts a part of a page into the bar over it. Where there is no bar, or no room in it, the
// part stands where the page has it.
import { computed } from 'vue';
import { places, type Place } from './bar';

const props = defineProps<{ place: Place; /** There is no room in the bar. */ off?: boolean }>();
const to = computed(() => (props.off ? null : places[props.place].value));
</script>

<template>
  <Teleport :to="to ?? 'body'" :disabled="!to"><slot /></Teleport>
</template>
