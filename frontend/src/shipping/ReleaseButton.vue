<script setup lang="ts">
// Begins a release of a repository whose releases are tags. It is the button of the page,
// unless something else comes first.
import { computed } from 'vue';
import { whyNot } from './answer';
import type { Repository } from './facts';

const props = defineProps<{ repository: Repository; second: boolean }>();
defineEmits<{ release: [] }>();
const why = computed(() => whyNot(props.repository));
</script>

<template>
  <button
    v-if="repository.by_tag && repository.waiting.length" type="button" class="btn" :class="{ ghost: second }"
    :disabled="repository.releasing || !!why" :title="why || undefined" @click="$emit('release')"
  >{{ repository.releasing ? 'Releasing…' : 'Release…' }}</button>
</template>
