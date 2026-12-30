<script setup lang="ts">
// The tasks that something came from, each with its page.
import type { ShippingTask } from '../api/types.gen';
import { t } from '../i18n';
import { taskLink } from '../lib/links';

defineProps<{ tasks: ShippingTask[] }>();
</script>

<template>
  <template v-for="(task, i) in tasks" :key="task.id">{{ i ? t(', ') : '' }}<RouterLink :to="taskLink(task.id)">{{ task.title }}</RouterLink></template>
</template>
