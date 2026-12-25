<script setup lang="ts">
// Finds out whether comments can be shared and keeps them in step while they
// can. Mounted with the plan, and draws nothing.
import { onBeforeUnmount } from 'vue';
import CommentStream from './CommentStream.vue';
import { useCommentStore } from './comments';

const comments = useCommentStore();
// Without an answer there are no comments to show, and the text needs none.
const ask = () => { comments.loadStatus().catch(() => {}); };
ask();
// The stream does not tell when the connection to the comment server comes or goes.
const timer = setInterval(() => { if (comments.mayChange) ask(); }, 5000);
onBeforeUnmount(() => clearInterval(timer));
</script>

<template><CommentStream v-if="comments.available" /></template>
