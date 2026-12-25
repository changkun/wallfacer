<script setup lang="ts">
// Loads the comments, and again whenever one of them changes. Mounted while
// they may be asked for, and draws nothing.
import { useSse } from '../lib/useSse';
import { useCommentStore } from './comments';

const comments = useCommentStore();
const load = () => { comments.load().catch(() => {}); };
load();
// The answer says where in the text each comment belongs now, the event does not.
useSse({ url: '/api/spec-comments/stream', listeners: { 'spec-comment': load }, onStaleRestart: load });
</script>

<template><slot /></template>
