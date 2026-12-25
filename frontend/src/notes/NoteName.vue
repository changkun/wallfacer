<script setup lang="ts">
// The note that something comes from, by its title.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { ApiError } from '../api/client';
import { noteLink } from '../lib/links';
import { useResource } from '../ui/resource';
import { titleOf } from './facts';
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
const name = computed(() => (note.data.value ? titleOf(note.data.value) : 'A note'));
</script>

<template>
  <span v-if="note.data.value === null">A note that was deleted</span>
  <RouterLink v-else class="link" :to="noteLink(id)">{{ name }}</RouterLink>
</template>
