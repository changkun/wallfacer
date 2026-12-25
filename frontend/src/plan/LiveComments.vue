<script setup lang="ts">
// Keeps the comments in step with the server. Mounted while they may be asked
// for, and draws nothing.
import { onBeforeUnmount } from 'vue';
import { useSse } from '../lib/useSse';
import { useCommentStore } from './comments';

const comments = useCommentStore();
// Without an answer there are no comments to show, and the text needs none.
const load = () => { comments.load().catch(() => {}); };
load();
// The answer says where in the text each comment belongs now, the event does not.
useSse({ url: '/api/spec-comments/stream', listeners: { 'spec-comment': load }, onStaleRestart: load });
// The stream does not tell when the connection to latere.ai comes or goes.
const timer = setInterval(() => { comments.loadStatus().catch(() => {}); }, 5000);
onBeforeUnmount(() => clearInterval(timer));
</script>

<template><slot /></template>
