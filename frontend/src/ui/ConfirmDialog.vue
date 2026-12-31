<script setup lang="ts">
// Draws the question that the dialog store holds: confirm, alert or prompt.
// Over the page it is a dialog; in a dialog that is open it is a part of it, at its
// foot. Mounted once, by the layout.
import { computed, nextTick, ref, watch } from 'vue';
import { dialogUnder, useLayer } from './layers';
import { useDialogStore } from './dialog';
import { isComposing } from './composing';

const dialog = useDialogStore();
const panel = ref<HTMLElement | null>(null);
const field = ref<HTMLInputElement | null>(null);
const forward = ref<HTMLButtonElement | null>(null);
const text = ref('');
const within = computed(() => (dialog.active ? dialogUnder(panel) : null));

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
  <Teleport :to="within ?? 'body'">
    <div v-if="dialog.active" :class="within ? 'confirm-within' : 'modal-overlay confirm-overlay'" @mousedown.self="dialog.dismiss()">
      <div
        ref="panel" class="confirm" :class="{ dialog: !within }" tabindex="-1"
        role="alertdialog" aria-modal="true" :aria-labelledby="dialog.active.title ? 'confirm-title' : 'confirm-message'"
        aria-describedby="confirm-message"
      >
        <h2 v-if="dialog.active.title" id="confirm-title" class="dialog-title">{{ dialog.active.title }}</h2>
        <p id="confirm-message" class="confirm__message">{{ dialog.active.message }}</p>
        <input
          v-if="dialog.active.prompt" ref="field" v-model="text" type="text" class="field"
          aria-labelledby="confirm-message" :placeholder="dialog.active.prompt.placeholder"
          @keydown.enter.prevent="onEnter"
        />
        <div class="confirm__buttons">
          <button v-if="!dialog.active.alert" type="button" class="btn ghost" @click="dialog.dismiss()">{{ dialog.active.cancelLabel }}</button>
          <button ref="forward" type="button" class="btn" :class="{ 'ghost danger': dialog.active.danger, merges: dialog.active.merges }" @click="dialog.accept()">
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
.confirm-within {
  position: absolute;
  inset: 0;
  z-index: 10;
  display: flex;
  flex-direction: column;
  justify-content: flex-end;
  background: color-mix(in srgb, var(--bg-card) 70%, transparent);
  animation: fade var(--dur-in) var(--ease-fluid);
}
.confirm {
  gap: 8px;
  padding: 18px 20px 16px;
  overflow-y: auto;
  overscroll-behavior-y: contain;
}
.confirm-within > .confirm {
  display: flex;
  flex-direction: column;
  border-top: 1px solid var(--rule);
  background: var(--bg-card);
  box-shadow: var(--sh-pop);
}
.confirm:focus {
  outline: none;
}
.confirm__message {
  margin: 0;
  font-size: var(--fs-base);
  line-height: 1.5;
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.confirm > .field {
  flex: none;
  margin-top: 4px;
}
.confirm__buttons {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 8px;
}
</style>
