<script setup lang="ts">
// What has to be true when the task is done, and what its agent shows for each of it. Whether
// that is enough is for the person to say, so nothing here is called passed.
import { computed } from 'vue';
import { withAuthToken } from '../../api/client';
import type { EvidenceKind, Requirement, Task } from '../../api/types';
import { EVIDENCE } from '../../lib/labels';
import { plainText } from '../../lib/plainText';
import { call } from '../../stores/call';
import { inWorkspace } from '../../stores/openWorkspace';
import AppIcon from '../../ui/AppIcon.vue';
import CommandLine from '../../ui/CommandLine.vue';
import LoadState from '../../ui/LoadState.vue';
import StateGlyph from '../../ui/StateGlyph.vue';
import type { IconName } from '../../ui/icons';
import { useResource } from '../../ui/resource';
import { isWorking } from './live';
import OpenSection from './OpenSection.vue';

const props = defineProps<{ task: Task }>();

const evidence = useResource(
  async (signal) => (await call('GET /tasks/{id}/evidence', { id: props.task.id, signal })).requirements,
  { reloadOn: [() => props.task.updated_at] },
);

/** What the person has to know before they accept the work. While it goes on, the rows say it. */
const state = computed(() => {
  const all = evidence.data.value;
  const ahead = isWorking(props.task) || props.task.status === 'backlog';
  if (!all?.length) return all && { word: ahead ? 'Not set' : EVIDENCE.none, tone: 'neutral' };
  const open = all.filter((r) => r.by === 'none').length;
  return ahead || !open ? null : { word: `${open} not checked`, tone: props.task.status === 'waiting' ? 'warn' : 'neutral' };
});

const ICON: Record<EvidenceKind, IconName> = { picture: 'image', test: 'test', output: 'terminal', none: 'minus' };
const keyOf = (r: Requirement, i: number) => `${i}:${r.says}`;
const pictureOf = (r: Requirement) => withAuthToken(inWorkspace(`/tasks/${props.task.id}/evidence/${encodeURIComponent(r.file ?? '')}`));
const outputsOf = (r: Requirement) => (r.before ? [{ title: 'Before the change', text: r.before }, { title: 'Now', text: r.after }] : [{ title: '', text: r.after }]);
</script>

<template>
  <OpenSection title="Requirements">
    <template v-if="state" #tools><span class="state" :class="`state-${state.tone}`">{{ state.word }}</span></template>
    <LoadState :of="evidence" failed="The requirements could not be loaded." :is-empty="(all) => !all.length" :lines="2">
      <template #default="{ value }">
        <ul class="card requirements" aria-label="Requirements">
          <li v-for="(r, i) in value" :key="keyOf(r, i)">
            <component :is="r.by === 'none' ? 'div' : 'details'">
              <component :is="r.by === 'none' ? 'div' : 'summary'" class="requirement">
                <img v-if="r.by === 'picture'" class="requirement__picture" :src="pictureOf(r)" alt="" loading="lazy">
                <span v-else class="requirement__kind"><AppIcon :name="ICON[r.by]" :size="14" /></span>
                <span class="requirement__says">{{ plainText(r.says) }}<span v-if="r.why" class="requirement__why">{{ plainText(r.why) }}</span></span>
                <span class="requirement__state">
                  <span v-if="r.before && !r.old" class="requirement__fixed" role="img" aria-label="Failed before the change, passes now">
                    <StateGlyph glyph="failed" label="" :size="13" /><AppIcon name="forward" :size="11" /><StateGlyph glyph="done" label="" :size="13" />
                  </span>
                  {{ r.old ? 'Before the last change' : EVIDENCE[r.by] }}
                </span>
                <AppIcon v-if="r.by !== 'none'" class="requirement__more" name="chevron-right" :size="12" />
              </component>
              <div v-if="r.by === 'picture'" class="requirement__shown">
                <a :href="pictureOf(r)" target="_blank" rel="noopener" title="Open the picture"><img :src="pictureOf(r)" :alt="plainText(r.says)" loading="lazy"></a>
              </div>
              <div v-else-if="r.by !== 'none'" class="requirement__shown">
                <CommandLine :command="r.run ?? ''" />
                <template v-for="o in outputsOf(r)" :key="o.title">
                  <h4 v-if="o.title">{{ o.title }}</h4>
                  <pre>{{ o.text }}</pre>
                </template>
              </div>
            </component>
          </li>
        </ul>
      </template>
    </LoadState>
  </OpenSection>
</template>

<style scoped>
.requirements {
  margin: 0;
  padding: 0;
  list-style: none;
}
.requirements > li + li {
  border-top: 1px solid var(--rule);
}
.requirement {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 40px;
  padding: 7px 12px;
  list-style: none;
}
summary.requirement {
  cursor: pointer;
}
summary.requirement:hover {
  background: var(--bg-hover);
}
.requirement::-webkit-details-marker {
  display: none;
}
.requirement__picture,
.requirement__kind {
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 26px;
  color: var(--ink-3);
}
.requirement__picture {
  border: 1px solid var(--rule);
  border-radius: var(--r-xs);
  object-fit: cover;
  object-position: top;
}
.requirement__says {
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
}
.requirement__why {
  display: block;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.requirement__state,
.requirement__fixed {
  display: flex;
  flex: none;
  align-items: center;
  gap: 6px;
}
.requirement__state {
  max-width: 45%;
  font-size: var(--fs-sm);
  color: var(--ink-3);
}
.requirement__fixed {
  gap: 3px;
}
/* The words of all rows end at the same edge, also of one that does not open. */
.requirement__more {
  flex: none;
  color: var(--ink-4);
}
div.requirement {
  padding-right: 34px;
}
details[open] .requirement__more {
  rotate: 90deg;
}
.requirement__shown {
  padding: 10px 12px 12px 58px;
}
.requirement__shown h4 {
  margin: 8px 0 4px;
  font-size: var(--fs-sm);
  font-weight: var(--fw-medium);
  color: var(--ink-3);
}
.requirement__shown pre {
  max-height: 260px;
  margin: 6px 0 0;
  overflow: auto;
  font: 12px / 1.55 var(--font-mono);
  letter-spacing: 0;
  color: var(--ink-2);
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.requirement__shown h4 + pre {
  margin-top: 0;
}
.requirement__shown a,
.requirement__shown a > img {
  display: block;
  width: fit-content;
  max-width: 100%;
}
.requirement__shown a > img {
  max-height: 60vh;
  border: 1px solid var(--rule);
  border-radius: var(--r-sm);
}
@media (max-width: 720px) {
  .requirement__shown {
    padding-left: 12px;
  }
  .requirement__state {
    max-width: 32%;
    text-align: right;
  }
}
</style>
