<script setup lang="ts">
// Loads the comments, and again whenever one of them changes. Mounted while
// they may be asked for, and draws nothing.
import { useSse } from '../lib/useSse';
import { useCommentStore } from './comments';
import { inWorkspace } from '../stores/openWorkspace';

const comments = useCommentStore();
const load = () => { comments.load().catch(() => {}); };
// The answer says where in the text each comment belongs now, the event does
// not. What changed before the server began to listen is not reported.
useSse({ url: () => inWorkspace('/spec-comments/stream'), listeners: { 'spec-comment': load }, onOpen: load });
</script>

<template><slot /></template>
