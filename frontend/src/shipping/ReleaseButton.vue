<script setup lang="ts">
// Begins a release of a repository whose releases are tags. It is the button of the page, or a quiet
// one beside others.
import { computed } from 'vue';
import { whyNot } from './answer';
import type { Repository } from './facts';

const props = defineProps<{ repository: Repository; quiet?: boolean }>();
defineEmits<{ release: [] }>();
const why = computed(() => whyNot(props.repository));
</script>

<template>
  <button type="button" class="btn" :class="quiet ? 'quiet lead' : 'sm'" :disabled="repository.releasing || !!why" :title="why || undefined" @click="$emit('release')">{{ repository.releasing ? t('Releasing…') : quiet ? t('Release') : t('Release…') }}</button>
</template>
