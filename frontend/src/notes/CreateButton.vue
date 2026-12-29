<script setup lang="ts">
// Makes a task or a spec of something to do. It says which, since a line can have both.
import AppIcon from '../ui/AppIcon.vue';
import type { Proposal } from './server';

defineProps<{ kind: Proposal['kind'] }>();
</script>

<template>
  <button type="button" class="btn quiet" :aria-label="`Create ${kind}`" :title="`Create ${kind}`"><AppIcon name="add" :size="13" /> {{ kind === 'spec' ? 'Spec' : 'Task' }}</button>
</template>
