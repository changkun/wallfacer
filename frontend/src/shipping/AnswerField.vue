<script setup lang="ts">
// Writes on GitHub in the person's name: in the thread of a comment, or below the
// pull request.
import { ref } from 'vue';
import { call, type BodyOf } from '../stores/call';
import { useAction } from '../ui/action';
import AtFoot from '../ui/AtFoot.vue';
import MarkdownField from '../ui/markdown/MarkdownField.vue';
import SendButton from '../ui/SendButton.vue';

const props = defineProps<{ folder: string; number: number; /** Of the comment that is answered. */ thread?: string; label: string; /** The text to begin with. */ start?: string }>();
const emit = defineEmits<{ close: [] }>();

const text = ref(props.start ?? '');
const posting = useAction((body: BodyOf<'POST /shipping/reviews/answer'>) => call('POST /shipping/reviews/answer', { body }), {
  failed: 'The reply was not posted.', done: 'Reply posted on GitHub', inline: true,
});
async function post() {
  if (await posting.run({ folder: props.folder, number: props.number, thread: props.thread, text: text.value.trim() })) emit('close');
}
</script>

<template>
  <AtFoot v-slot="{ there }" :about="label" leave="Cancel" @leave="$emit('close')">
    <div class="answer" :class="{ 'answer--there': there }">
      <MarkdownField v-model="text" small :rows="2" :label="label" :placeholder="there ? 'Reply' : label">
        <button v-if="!there" type="button" class="btn quiet answer__cancel" @click="$emit('close')">Cancel</button>
        <SendButton label="Post" :disabled="!text.trim()" :busy="posting.busy()" @click="post">{{ posting.busy() ? 'Posting…' : 'Post' }}</SendButton>
      </MarkdownField>
      <p v-if="posting.error.value" class="answer__error" role="alert">{{ posting.error.value }}</p>
    </div>
  </AtFoot>
</template>

<style scoped>
.answer {
  min-width: 0;
  margin: 6px 0;
}
.answer--there {
  margin: 0;
}
.answer__cancel {
  margin-left: auto;
}
.answer__error {
  margin: 6px 0 0;
  color: var(--err-ink);
  font-size: var(--fs-sm);
}
</style>
