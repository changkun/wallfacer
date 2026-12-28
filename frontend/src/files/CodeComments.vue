<script setup lang="ts">
// The comments on code that are not done, the last one first. Those on specs are in the plan.
import { computed, ref } from 'vue';
import CommentCard from '../comments/CommentCard.vue';
import LostComments from '../comments/LostComments.vue';
import { useThreadStore, type Thread } from '../comments/threads';
import { plural } from '../lib/format';
import { basename, pathIn } from '../lib/paths';
import { plainText } from '../lib/plainText';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import AppDialog from '../ui/AppDialog.vue';
import { useEditorTabsStore } from './editorTabs';
import PanelRow from './PanelRow.vue';
import PanelSection from './PanelSection.vue';

const emit = defineEmits<{ chosen: [] }>();
const threads = useThreadStore();
const tabs = useEditorTabsStore();
const workspace = useOpenWorkspaceStore();

const onCode = computed(() => threads.of('').filter((t) => t.receiver?.kind === 'task'));
const open = computed(() => onCode.value.filter((t) => t.state !== 'resolved').reverse());
const placed = computed(() => open.value.filter((t) => t.to > 0));
const lost = computed(() => onCode.value.filter((t) => !t.to).map((t) => ({ id: t.id, path: t.path, lines: t.lines, resolved: t.state === 'resolved', thread: t })));
const lostOpen = computed(() => open.value.length - placed.value.length);
const showingLost = ref(false);

const words = (t: Thread) => plainText(t.said.findLast((c) => c.text)?.text);
const facts = (t: Thread) => `${basename(t.path)}:${t.to} · ${threads.stateOf(t)}`;
function show(t: Thread) {
  const folder = t.folder || workspace.folders[0];
  tabs.openFile(folder, pathIn(folder, t.path), { line: t.to });
  emit('chosen');
}
</script>

<template>
  <PanelSection v-if="open.length" title="Comments" :count="open.length" kept="wallfacer-explorer-comments-open">
    <PanelRow v-for="t in placed" :key="t.id" :name="words(t)" :facts="facts(t)" :more="t.path" @click="show(t)" />
    <PanelRow v-if="lostOpen" :name="plural(lostOpen, 'comment')" facts="On lines that are not there any more" @click="showingLost = true" />
  </PanelSection>
  <AppDialog :open="showingLost && lost.length > 0" title="Comments on lines that are not there any more" size="wide" @close="showingLost = false">
    <LostComments v-slot="{ of }" :of="lost"><CommentCard about="" :thread="of.thread" /></LostComments>
  </AppDialog>
</template>
