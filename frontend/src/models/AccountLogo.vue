<script setup lang="ts">
// The logo of an account beside its name.
import type { ModelAccount } from '../api/types.gen';
import LogoMark from '../ui/LogoMark.vue';
import { ACCOUNT_LOGO } from './models';

defineProps<{ account: ModelAccount }>();
</script>

<template>
  <LogoMark :name="ACCOUNT_LOGO[account]" :size="16" plain />
</template>
