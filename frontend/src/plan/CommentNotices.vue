<script setup lang="ts">
// Under a spec: the comments that have lost their place in it, and who sees what is said about
// specs.
import { computed } from 'vue';
import CommentCard from '../comments/CommentCard.vue';
import LostComments from '../comments/LostComments.vue';
import { useThreadStore, type Thread } from '../comments/threads';
import { useOrganizationsStore } from '../stores/organizations';
import { useSpecStore } from '../stores/specs';
import { useAction } from '../ui/action';
import { useSharingStore } from './sharing';
import { isOn } from './threads';

const props = defineProps<{ path: string; folder: string }>();

const specs = useSpecStore();
const comments = useThreadStore();
const organizations = useOrganizationsStore();
const sharing = useSharingStore();
/** No page shows what was said about a spec that is gone. */
const isGone = (t: Thread) => specs.loaded && t.receiver?.kind === 'chat' && !specs.find(t.path, t.folder || undefined) && !specs.folders.some((f) => f.roadmap?.path === t.path);
const lost = computed(() => comments.of('')
  .filter((t) => t.from === 0 && (isOn(t, props) || isGone(t)))
  .map((t) => ({ id: t.id, path: isOn(t, props) ? '' : t.path, lines: t.lines, resolved: t.state === 'resolved', thread: t })));
const turnOn = useAction(async () => {
  await organizations.connect(true);
  await comments.load('');
}, { failed: 'Comments are still only yours.' });
</script>

<template>
  <div class="comment-notices">
    <section v-if="lost.length">
      <h2>Comments on lines that are not there any more</h2>
      <LostComments v-slot="{ of }" :of="lost"><CommentCard about="" :thread="of.thread" /></LostComments>
    </section>
    <p v-if="comments.failed('')" role="alert">
      <span>The comments could not be loaded. {{ comments.failed('') }}</span>
      <button type="button" class="btn quiet" @click="comments.load('')">Try again</button>
    </p>
    <template v-if="sharing.available">
      <p v-if="sharing.signedOut">Sign in to see what your team says about specs.</p>
      <p v-else-if="!sharing.on">
        <span v-if="sharing.organization">The connection to {{ sharing.organization.name }} is off, so only you see your comments.</span>
        <span v-else>Only you see your comments. Shared, everybody in your organization who works on this repository sees those on specs.</span>
        <button type="button" class="btn quiet" :disabled="turnOn.busy()" @click="turnOn.run()">{{ sharing.organization ? 'Turn it on' : 'Share comments' }}</button>
      </p>
      <p v-else-if="sharing.trouble" role="status">{{ sharing.trouble }}</p>
      <p v-if="comments.unreadable.length">
        <span>Comments on {{ comments.unreadable.join(', ') }} are not here, because the host does not let you read {{ comments.unreadable.length === 1 ? 'it' : 'them' }} from this computer. <code>git fetch</code> in the folder says why.</span>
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
