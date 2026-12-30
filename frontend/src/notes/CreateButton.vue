<script setup lang="ts">
// Makes a task or a spec of something to do. It says which, since a line can have both.
import AppIcon from '../ui/AppIcon.vue';
import type { Proposal } from './server';

defineProps<{ kind: Proposal['kind'] }>();
</script>

<template>
  <button type="button" class="btn quiet" :aria-label="kind === 'spec' ? t('Create spec') : t('Create task')" :title="kind === 'spec' ? t('Create spec') : t('Create task')"><AppIcon name="add" :size="13" /> {{ kind === 'spec' ? t('Spec') : t('Task') }}</button>
</template>
