<script setup lang="ts">
// A setting that nearly nobody changes. It has a row only while somebody has changed it, with
// what it is now and the way back to what holds for everybody else.
import { t } from '../i18n';
import { useAction } from '../ui/action';

const props = defineProps<{
  label: string;
  /** What it is set to. */
  value: string;
  /** What it does, where the label leaves that open. */
  title?: string;
  reset: () => Promise<unknown>;
}>();
const resetting = useAction(() => props.reset(), { failed: t('The setting was not saved.') });
</script>

<template>
  <div class="row">
    <span class="row-main"><span class="row-title" :title="title">{{ label }}</span></span>
    <span class="row-end">
      <span class="row-help">{{ value }}</span>
      <button type="button" class="btn quiet" :aria-label="t('Reset {0}', label)" title="Use the default" :disabled="resetting.busy()" @click="resetting.run()">Reset</button>
    </span>
  </div>
</template>
