<script setup lang="ts">
// A picture among the files, as large as it is or as the page allows, with its size below.
import { onUnmounted, ref, watch } from 'vue';
import { bytes } from '../lib/format';
import AppIcon from '../ui/AppIcon.vue';

const props = defineProps<{ of: Blob; name: string }>();

const address = ref('');
const size = ref('');
const broken = ref(false);
function show(picture: Blob | null) {
  if (address.value) URL.revokeObjectURL(address.value);
  address.value = picture ? URL.createObjectURL(picture) : '';
  broken.value = false;
}
watch(() => props.of, show, { immediate: true });
onUnmounted(() => show(null));

function measure(e: Event) {
  const { naturalWidth: w, naturalHeight: h } = e.target as HTMLImageElement;
  size.value = `${w} × ${h}`;
}
</script>

<template>
  <div v-if="broken" class="picture"><AppIcon name="file" :size="24" /><p>This picture cannot be shown. Its file has {{ bytes(of.size) }}.</p></div>
  <figure v-else class="picture">
    <img :src="address" :alt="name" @load="measure" @error="broken = true">
    <figcaption>{{ size ? t('{0}, {1}', { as: 'size' }, size, bytes(of.size)) : bytes(of.size) }}</figcaption>
  </figure>
</template>

<style scoped>
.picture {
  flex: 1;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 0;
  margin: 0;
  padding: 24px;
  color: var(--ink-3);
}
.picture > img {
  min-height: 0;
  max-width: 100%;
  object-fit: scale-down;
}
.picture > figcaption {
  font-size: var(--fs-sm);
}
.picture > p {
  margin: 0;
}
</style>
