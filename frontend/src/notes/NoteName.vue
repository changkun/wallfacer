<script setup lang="ts">
// The note that something comes from, by its name.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { ApiError } from '../api/client';
import { t } from '../i18n';
import { noteLink } from '../lib/links';
import { useResource } from '../ui/resource';
import { readNote } from './server';

const props = defineProps<{ id: string }>();
/** Null is a note that was deleted. */
const note = useResource(async (signal) => {
  try {
    return await readNote(props.id, signal);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}, { forgetOn: [() => props.id] });
const name = computed(() => note.data.value?.name ?? t('Note'));
</script>

<template>
  <span v-if="note.data.value === null">Deleted note</span>
  <RouterLink v-else class="link" :to="noteLink(id)">{{ name }}</RouterLink>
</template>
