<script setup lang="ts">
// Begins a release of a repository whose releases are tags. It is the button of the page.
import { computed } from 'vue';
import { whyNot } from './answer';
import type { Repository } from './facts';

const props = defineProps<{ repository: Repository }>();
defineEmits<{ release: [] }>();
const why = computed(() => whyNot(props.repository));
</script>

<template>
  <button type="button" class="btn sm" :disabled="repository.releasing || !!why" :title="why || undefined" @click="$emit('release')">{{ repository.releasing ? 'Releasing…' : 'Release…' }}</button>
</template>
