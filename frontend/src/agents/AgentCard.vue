<script setup lang="ts">
// An agent of the person's own among others: what it does, what it may do with files, which
// model it always has, and how its last runs ended.
import { computed } from 'vue';
import type { Agent } from '../api/types';
import { plural } from '../lib/format';
import type { Glyph } from '../lib/labels';
import { agentLink } from '../lib/links';
import { chosenModel, logoOf, modelName } from '../models/models';
import { useConfigStore } from '../stores/config';
import LogoMark from '../ui/LogoMark.vue';
import MarkTile from '../ui/MarkTile.vue';
import RunStrip from '../ui/RunStrip.vue';
import FilesMark from './FilesMark.vue';
import { filesOf } from './agentForm';
import { markOf } from './marks';

const props = defineProps<{ agent: Agent; runs: Glyph[] }>();
const config = useConfigStore();
const name = computed(() => props.agent.title || props.agent.slug);
const model = computed(() => chosenModel(config.server, props.agent));
</script>

<template>
  <li class="card pick">
    <div class="pick__text pick__text--marked">
      <MarkTile v-bind="markOf(agent, name)" :size="36" />
      <div>
        <h3><RouterLink class="pick__link" :to="agentLink(agent.slug)">{{ name }}</RouterLink></h3>
        <p v-if="agent.description">{{ agent.description }}</p>
      </div>
      <span class="pick__corner"><LogoMark v-if="model" :name="logoOf(config.server, model)" :label="modelName(config.server, model)" :size="15" /><FilesMark :files="filesOf(agent)" /></span>
    </div>
    <div v-if="runs.length" class="pick__foot pick__foot--marked"><RunStrip :runs="runs" /><span>{{ plural(runs.length, 'run') }}</span></div>
  </li>
</template>
