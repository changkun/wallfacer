<script setup lang="ts">
// One change of the activity: who accepted it, or wrote it where that is not known, what had
// looked at it, and when it came. Its page has the rest.
import { computed } from 'vue';
import { ago, dateTime } from '../lib/format';
import { commitLink } from '../lib/links';
import { useNow } from '../lib/useNow';
import AppIcon from '../ui/AppIcon.vue';
import { signsOf, whoOf, type Change } from './record';
import ShippingRow from './ShippingRow.vue';

const props = defineProps<{ change: Change; folder: string; /** The page of the repository on the host, or ''. */ url: string }>();

const now = useNow();
const who = computed(() => whoOf(props.change));
const signs = computed(() => signsOf(props.change));
</script>

<template>
  <ShippingRow :name="change.title" :to="commitLink(folder, change.commit)" :fact="who.text" :person="who.person" :mark="ago(change.at, now)" :hint="dateTime(change.at, now)">
    <template v-if="signs.length || change.pull" #default><span class="activity-row">
      <a v-if="change.pull && url" class="reach" :href="`${url}/pull/${change.pull}`" target="_blank" rel="noopener" :aria-label="`#${change.pull} on GitHub`">#{{ change.pull }}</a>
      <span v-else-if="change.pull">#{{ change.pull }}</span>
      <span v-for="sign in signs" :key="sign.name" class="activity-row__sign" role="img" :aria-label="sign.name" :title="sign.name" :style="{ color: sign.hue }"><AppIcon :name="sign.icon" :size="15" /></span>
    </span></template>
  </ShippingRow>
</template>

<style scoped>
.activity-row {
  display: flex;
  align-items: center;
  gap: 8px;
  color: var(--ink-3);
  font-size: var(--fs-sm);
}
.activity-row a {
  color: inherit;
  text-decoration: none;
}
.activity-row a:hover {
  color: var(--ink);
  text-decoration: underline;
}
.activity-row__sign {
  display: flex;
}
</style>
