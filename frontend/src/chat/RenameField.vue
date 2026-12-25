<script setup lang="ts">
// The name of a chat while it is changed. A name that was not saved stays in
// the field, with the reason.
import { onMounted, ref } from 'vue';
import { useAction } from '../ui/action';
import { useChatStore } from './chats';
import { isComposing } from '../ui/composing';

const props = defineProps<{ chat: string }>();
const emit = defineEmits<{ done: [] }>();

const chats = useChatStore();
const before = chats.nameOf(props.chat);
const name = ref(before);
const field = ref<HTMLInputElement | null>(null);
onMounted(() => { field.value?.focus(); field.value?.select(); });

const saving = useAction(async (to: string) => { await chats.rename(props.chat, to); }, { failed: 'The chat was not renamed.', inline: true });
let left = false;
async function save() {
  const to = name.value.trim();
  if (left) return;
  if (!to || to === before || await saving.run(to)) leave();
}
function leave() {
  if (left) return;
  left = true;
  emit('done');
}
function onKey(e: KeyboardEvent) {
  if (isComposing(e)) return;
  if (e.key === 'Enter') { e.preventDefault(); void save(); }
  if (e.key === 'Escape') { e.preventDefault(); leave(); }
}
</script>

<template>
  <span class="rename" @click.stop>
    <input ref="field" v-model="name" class="field rename__field" aria-label="Name of the chat" :aria-invalid="!!saving.error.value" @keydown="onKey" @blur="!saving.error.value && save()">
    <span v-if="saving.error.value" class="rename__error" role="alert">{{ saving.error.value }}</span>
  </span>
</template>

<style scoped>
.rename {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
  max-width: 420px;
}
.rename__field {
  width: 100%;
  min-height: 28px;
  padding: 2px 8px;
}
.rename__error {
  font-size: var(--fs-sm);
  color: var(--err-ink);
}
</style>
