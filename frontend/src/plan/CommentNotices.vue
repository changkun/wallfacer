<script setup lang="ts">
// Under a spec: the comments that have lost their place in it, and who sees what is said about
// specs.
import { computed } from 'vue';
import CommentCard from '../comments/CommentCard.vue';
import LostComments from '../comments/LostComments.vue';
import { useThreadStore, type Thread } from '../comments/threads';
import { useOrganizationsStore } from '../stores/organizations';
import { useOpenWorkspaceStore } from '../stores/openWorkspace';
import { useSpecStore } from '../stores/specs';
import { useAction } from '../ui/action';
import MoveSpecs from './MoveSpecs.vue';
import { useSharingStore } from './sharing';
import { isOn } from './threads';

const props = defineProps<{ path: string; folder: string }>();

const specs = useSpecStore();
const comments = useThreadStore();
const organizations = useOrganizationsStore();
const sharing = useSharingStore();
const workspace = useOpenWorkspaceStore();
const inApp = computed(() => workspace.specsAt[props.folder]?.folder === '');
/** No page shows what was said about a spec that is gone. */
const isGone = (t: Thread) => specs.loaded && t.receiver?.kind === 'chat' && !specs.find(t.path, t.folder || undefined) && !specs.folders.some((f) => f.roadmap?.path === t.path);
const lost = computed(() => comments.of('')
  .filter((t) => t.from === 0 && (isOn(t, props) || isGone(t)))
  .map((t) => ({ id: t.id, path: isOn(t, props) ? '' : t.path, lines: t.lines, resolved: t.state === 'resolved', thread: t })));
const turnOn = useAction(async () => {
  await organizations.connect(true);
  await comments.load('');
}, { failed: 'The comments could not be shared.' });
</script>

<template>
  <div class="comment-notices">
    <section v-if="lost.length">
      <h2>Comments on removed lines</h2>
      <LostComments v-slot="{ of }" :of="lost"><CommentCard about="" :thread="of.thread" /></LostComments>
    </section>
    <p v-if="comments.failed('')" role="alert">
      <span>The comments could not be loaded. {{ comments.failed('') }}</span>
      <button type="button" class="btn quiet" @click="comments.load('')">Try again</button>
    </p>
    <MoveSpecs v-if="sharing.available && inApp" :repository="folder">This spec is only on this computer.</MoveSpecs>
    <template v-else-if="sharing.available">
      <p v-if="sharing.signedOut">Sign in to share comments with your team.</p>
      <p v-else-if="!sharing.on">
        <span v-if="sharing.organization">Comments are private while {{ sharing.organization.name }} is disconnected.</span>
        <span v-else>Comments are private. Share those on specs with your organization?</span>
        <button type="button" class="btn quiet" :disabled="turnOn.busy()" @click="turnOn.run()">{{ sharing.organization ? 'Connect' : 'Share comments' }}</button>
      </p>
      <p v-else-if="sharing.trouble" role="status">{{ sharing.trouble }}</p>
      <p v-if="comments.unreadable.length">
        <span>Comments on {{ comments.unreadable.join(', ') }} could not be loaded: no read access to the repository. Run <code>git fetch</code> in the folder for details.</span>
      </p>
    </template>
  </div>
</template>

<style scoped>
.comment-notices {
  display: flex;
  flex-direction: column;
  gap: 6px;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.comment-notices section {
  max-width: 720px;
  margin-bottom: 12px;
  color: var(--ink);
}
.comment-notices h2 {
  margin: 0 0 10px;
  font-size: var(--fs-base);
  font-weight: var(--fw-medium);
}
.comment-notices > p {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  margin: 0;
}
</style>
