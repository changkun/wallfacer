<script setup lang="ts">
// Under the text: whether comments can be written and read, and which of them
// have lost their place.
import { computed, ref } from 'vue';
import { RouterLink } from 'vue-router';
import { plural } from '../lib/format';
import { useAction } from '../ui/action';
import { useCommentStore } from './comments';
import LostComments from './LostComments.vue';
import { outOfStep, withoutPlace } from './threads';

const comments = useCommentStore();
const lost = computed(() => withoutPlace(comments.threads));
const behind = computed(() => outOfStep(comments.threads));
const reviewing = ref(false);
const turnOn = useAction(comments.turnOn, { failed: 'Comments were not turned on.' });
</script>

<template>
  <div v-if="comments.status?.available || comments.noServer" class="comment-notices">
    <p v-if="comments.noServer">
      <span>Comments on specs go over a Wallfacer server, and this computer is connected to none. Connect it with <code>wallfacer auth login --server &lt;address&gt;</code>.</span>
      <RouterLink class="link" to="/docs/guide/plan#connecting-to-a-server">How to connect to a server</RouterLink>
    </p>
    <p v-else-if="comments.signedOut">Sign in to comment on specs.</p>
    <p v-else-if="!comments.on">
      <span>Comments on specs are off. Once they are on, the server shares them with everybody in {{ comments.joined ? `“${comments.joined.organization}”` : 'your organization' }} who works on this repository.</span>
      <button type="button" class="btn quiet" :disabled="turnOn.busy()" @click="turnOn.run()">{{ turnOn.busy() ? 'Turning on…' : 'Turn on' }}</button>
    </p>
    <template v-else>
      <p v-if="comments.trouble" role="status">{{ comments.trouble }}</p>
      <p v-if="comments.unreadable.length">
        <span>Comments on {{ comments.unreadable.join(', ') }} are not here, because the host does not let you read {{ comments.unreadable.length === 1 ? 'it' : 'them' }} from this computer. <code>git fetch</code> in the folder says why.</span>
      </p>
      <p v-if="behind">
        <span>{{ plural(behind, 'comment') }} {{ behind === 1 ? 'was' : 'were' }} written about another version of the specs than yours.</span>
        <button v-if="lost.length" type="button" class="btn quiet" @click="reviewing = true">Review {{ lost.length }} without a place</button>
      </p>
      <LostComments :open="reviewing" :threads="lost" @close="reviewing = false" />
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
.comment-notices p {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  margin: 0;
}
</style>
