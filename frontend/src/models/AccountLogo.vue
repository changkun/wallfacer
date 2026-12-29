<script setup lang="ts">
// The logo of an account beside its name.
import type { ModelAccount } from '../api/types.gen';
import LogoMark from '../ui/LogoMark.vue';
import { ACCOUNT_LOGO } from './models';

withDefaults(defineProps<{ account: ModelAccount; size?: number }>(), { size: 16 });
</script>

<template>
  <LogoMark :name="ACCOUNT_LOGO[account]" :size="size" plain />
</template>
