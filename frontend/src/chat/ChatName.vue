<script setup lang="ts">
// The chat that something comes from, by its name. A press opens it.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { projectLink } from '../lib/links';
import { useChatStore } from './chats';

const props = defineProps<{ id: string }>();
const chats = useChatStore();
const deleted = computed(() => !!chats.list.data.value && !chats.find(props.id));
</script>

<template>
  <span v-if="deleted">Deleted chat</span>
  <RouterLink v-else class="link" :to="projectLink(chats.find(id)?.project ?? '', id)">{{ chats.find(id) ? chats.nameOf(id) : t('Chat') }}</RouterLink>
</template>
