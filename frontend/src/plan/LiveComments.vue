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
// The stream does not tell when the connection to a server comes or goes, nor a
// command in a terminal that this computer has been connected to one.
const timer = setInterval(ask, 5000);
onBeforeUnmount(() => clearInterval(timer));
</script>

<template><CommentStream v-if="comments.available" /></template>
