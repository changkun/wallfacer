<script setup lang="ts">
// Draws the question that the dialog store holds: confirm, alert or prompt.
// Mounted once, by the layout.
import { nextTick, ref, watch } from 'vue';
import AppIcon from './AppIcon.vue';
import { useLayer } from './layers';
import { useDialogStore } from './dialog';
import { isComposing } from './composing';

const dialog = useDialogStore();
const panel = ref<HTMLElement | null>(null);
const field = ref<HTMLInputElement | null>(null);
const forward = ref<HTMLButtonElement | null>(null);
const text = ref('');

useLayer(panel, () => dialog.active !== null, {
  modal: true,
  close: () => dialog.dismiss(),
  // Enter presses what has the focus, so the focus starts where that does no
  // harm: in the field, on the forward button, or on Cancel (the first control)
  // when the action destroys something.
  initialFocus: () => field.value ?? (dialog.active?.danger ? null : forward.value),
});

watch(() => dialog.active, async (request) => {
  if (!request?.prompt) return;
  text.value = request.prompt.initial;
  await nextTick();
  field.value?.select();
}, { immediate: true });
function onEnter(e: KeyboardEvent) {
  if (!isComposing(e)) dialog.accept();
}
watch(text, (value) => dialog.setPromptValue(value), { flush: 'sync' });
</script>

<template>
  <Teleport to="body">
    <div v-if="dialog.active" class="modal-overlay confirm-overlay" @mousedown.self="dialog.dismiss()">
      <div
        ref="panel" class="dialog confirm" :class="{ 'confirm--danger': dialog.active.danger }" tabindex="-1"
        role="alertdialog" aria-modal="true" :aria-labelledby="dialog.active.title ? 'confirm-title' : 'confirm-message'"
        aria-describedby="confirm-message"
      >
        <div v-if="dialog.active.title" class="dialog-head">
          <div class="dialog-head__main">
            <h2 id="confirm-title" class="dialog-title">{{ dialog.active.title }}</h2>
          </div>
        </div>
        <div class="dialog-body confirm-body" :class="{ 'confirm-body--untitled': !dialog.active.title }">
          <AppIcon v-if="dialog.active.danger" class="confirm-icon" name="alert" :size="18" />
          <div class="confirm-main">
            <p id="confirm-message" class="confirm-message">{{ dialog.active.message }}</p>
            <input
              v-if="dialog.active.prompt" ref="field" v-model="text" type="text" class="field confirm-input"
              aria-labelledby="confirm-message" :placeholder="dialog.active.prompt.placeholder"
              @keydown.enter.prevent="onEnter"
            />
          </div>
        </div>
        <div class="dialog-foot confirm-actions">
          <button v-if="!dialog.active.alert" type="button" class="btn ghost" @click="dialog.dismiss()">{{ dialog.active.cancelLabel }}</button>
          <button ref="forward" type="button" class="btn" :class="{ 'ghost danger': dialog.active.danger }" @click="dialog.accept()">
            {{ dialog.active.confirmLabel }}
          </button>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.confirm-overlay {
  position: fixed;
  inset: 0;
  z-index: calc(var(--z-layer) + 1);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}
.dialog:focus {
  outline: none;
}
/* The confirm is the 440px dialog: message (with a warning glyph when the
   action is destructive), an optional prompt field, and a foot whose forward
   button is ink, or the danger ghost when it destroys something. */
.confirm-body {
  display: flex;
  align-items: flex-start;
  gap: 12px;
}
.confirm-body--untitled {
  padding-top: 20px;
}
.confirm-icon {
  flex: none;
  margin-top: 1px;
  color: var(--err-ink);
}
.confirm-main {
  flex: 1;
  min-width: 0;
}
.confirm-message {
  margin: 0;
  font-size: var(--fs-md);
  line-height: 1.5;
  color: var(--ink);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.confirm-input {
  margin-top: 12px;
}
</style>
