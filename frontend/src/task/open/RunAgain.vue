<script setup lang="ts">
// Runs a hook or a review again.
import { t } from '../../i18n';
import { useAction } from '../../ui/action';

const props = defineProps<{ again: () => Promise<unknown> }>();
const repeating = useAction(() => props.again(), { failed: t('The hook was not started.') });
</script>

<template>
  <button type="button" class="btn quiet" :disabled="repeating.busy()" @click="repeating.run()">Rerun</button>
</template>
