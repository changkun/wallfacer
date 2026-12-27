<script setup lang="ts">
// The brief for the event of a note: the text, what it was made from, and having it
// written.
import { computed } from 'vue';
import { RouterLink } from 'vue-router';
import { dateTime } from '../lib/format';
import { noteLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import { useAction } from '../ui/action';
import AppIcon from '../ui/AppIcon.vue';
import MarkdownText from '../ui/MarkdownText.vue';
import { ANSWER_PROBLEM } from '../lib/labels';
import { titleOf } from './facts';
import { writeBrief, type Note } from './server';

const props = defineProps<{ note: Note }>();
const emit = defineEmits<{ change: [Note] }>();
const now = useNow();
const brief = computed(() => props.note.brief);

const starting = useAction(async () => { emit('change', await writeBrief(props.note.id)); }, { failed: 'The brief is not written.', inline: true });
</script>

<template>
  <p v-if="brief?.state === 'writing'" class="brief__line" role="status"><AppIcon name="spinner" :size="13" /> An agent writes the brief.</p>
  <template v-else>
    <p v-if="brief?.problem" class="brief__line brief__failed" role="alert">The brief was not written. {{ ANSWER_PROBLEM[brief.problem] }}</p>
    <p v-else-if="!brief?.text" class="brief__line">An agent can write a page about where things stand: what was decided and promised before, what became of it, and what has landed since.</p>
    <p v-if="starting.error.value" class="brief__line brief__failed" role="alert">{{ starting.error.value }}</p>
  </template>
  <MarkdownText v-if="brief?.text" class="brief__text" :text="brief.text" />
  <p v-if="brief?.text && brief.state === 'done'" class="brief__line brief__from">
    Written {{ dateTime(brief.since!, now) }}<template v-if="brief.from?.length">, from <template v-for="(from, i) in brief.from" :key="from.id">{{ i ? ', ' : '' }}<RouterLink class="link" :to="noteLink(from.id)">{{ titleOf(from) }}</RouterLink> of {{ dateTime(from.at, now) }}</template></template>.
  </p>
  <button v-if="brief?.state !== 'writing'" type="button" class="btn sm" :class="{ ghost: brief?.text }" :disabled="starting.busy()" @click="starting.run()">
    {{ brief?.text ? 'Write it again' : brief?.problem ? 'Try again' : 'Write a brief' }}
  </button>
</template>

<style scoped>
.brief__line {
  margin: 0 0 12px;
  max-width: 68ch;
  color: var(--ink-2);
  font-size: var(--fs-base);
  line-height: 1.5;
}
.brief__line svg {
  display: inline-block;
  vertical-align: -2px;
}
.brief__failed {
  color: var(--err-ink);
}
.brief__from {
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.brief__text {
  margin-bottom: 14px;
  max-width: 68ch;
}
</style>
