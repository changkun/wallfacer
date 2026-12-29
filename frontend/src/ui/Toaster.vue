<script setup lang="ts">
import { ref } from 'vue';
import AppIcon from './AppIcon.vue';
import { useGlide } from './motion';
import { useToastStore } from './toast';
const toast = useToastStore();
const stack = ref<HTMLElement | null>(null);
useGlide(stack, 'toast', () => toast.toasts.map((t) => t.id).join());
</script>

<template>
  <Teleport to="body">
    <div ref="stack" class="toaster">
      <div
        v-for="t in toast.toasts"
        :key="t.id"
        :data-toast="t.id"
        class="pop toast"
        :class="'toast--' + t.kind"
        :role="t.kind === 'error' ? 'alert' : 'status'"
      >
        <span class="toast__dot" aria-hidden="true"></span>
        <span class="toast__msg">
          {{ t.message }}
          <span v-if="t.text" class="toast__text">{{ t.text }}</span>
        </span>
        <button
          v-if="t.action"
          type="button"
          class="btn sm toast__action"
          @click="t.action.run()"
        >{{ t.action.label }}</button>
        <button type="button" class="icon-btn sm toast__close" aria-label="Dismiss" @click="toast.dismiss(t.id)"><AppIcon name="close" :size="12" /></button>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
/* A stack of popover rows: a tone dot, the message, an optional ink action and
   a quiet dismiss. In the middle of the top bar they lie over no field on a wide
   screen, and over the fewest on a narrow one; texts are written at the bottom.
   It is centered without a transform, which would move what fades out: that is
   placed in the window (useGlide). */
.toaster {
  position: fixed;
  top: 8px;
  left: 0;
  right: 0;
  z-index: var(--z-toast);
  display: flex;
  flex-direction: column;
  gap: 8px;
  width: min(380px, calc(100vw - 32px));
  margin: 0 auto;
}
.toast {
  flex-direction: row;
  align-items: center;
  gap: 10px;
  padding: 10px 8px 10px 14px;
  font-size: var(--fs-base);
  color: var(--ink);
}
.toast__dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex: none;
  background: var(--run);
}
.toast--success .toast__dot { background: var(--ok); }
.toast--error .toast__dot { background: var(--err); }
.toast__msg {
  flex: 1 1 auto;
  min-width: 0;
  overflow-wrap: anywhere;
  line-height: 1.4;
}
.toast__text {
  display: block;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.toast__action {
  white-space: nowrap;
}
</style>
