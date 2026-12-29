<script setup lang="ts">
// One board that the team shares: its tasks, the open one, and its settings.
import { computed, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { ONE_COLUMN } from '../board/folding';
import { useMedia } from '../lib/useSize';
import BoardRows from '../team/BoardRows.vue';
import { whoseChoices, EVERYBODY } from '../team/board';
import NewTeamTask from '../team/NewTeamTask.vue';
import TeamColumns from '../team/TeamColumns.vue';
import TeamTask from '../team/TeamTask.vue';
import AppDialog from '../ui/AppDialog.vue';
import AppIcon from '../ui/AppIcon.vue';
import AppSelect from '../ui/AppSelect.vue';
import { barIsTight } from '../ui/bar';
import InBar from '../ui/InBar.vue';
import LoadState from '../ui/LoadState.vue';
import SettingsCard from '../ui/SettingsCard.vue';
import { useBoardLive } from './boardLive';

const props = defineProps<{ org: string; id: string }>();
/** The person does not see the board any more. */
const emit = defineEmits<{ gone: [] }>();
const route = useRoute();
const router = useRouter();

const live = useBoardLive(props.org, () => props.id, () => emit('gone'));
const choices = computed(() => (live.data.value ? whoseChoices(live.data.value.view) : []));
const asked = ref(EVERYBODY);
// Whoever was chosen can go, and come back.
const whose = computed(() => (choices.value.some((c) => c.value === asked.value) ? asked.value : EVERYBODY));

const onPhone = useMedia(ONE_COLUMN);
const writing = ref(false);
const settings = ref(false);
// The open task is in the address, which can be sent to somebody.
const openId = computed(() => (typeof route.query.task === 'string' ? route.query.task : ''));
const close = () => router.replace({ query: { board: props.id } });
</script>

<template>
  <LoadState v-slot="{ value }" :of="live" failed="The board could not be loaded.">
    <div class="team">
      <InBar place="tools" :off="barIsTight">
        <div class="team__bar">
          <slot />
          <AppSelect v-model="asked" :options="choices" aria-label="Assignee" small />
          <button v-if="onPhone" type="button" class="icon-btn" title="New task" aria-label="New task" @click="writing = true"><AppIcon name="add" /></button>
          <button type="button" class="icon-btn" title="Board settings" aria-label="Board settings" @click="settings = true"><AppIcon name="settings" /></button>
        </div>
      </InBar>
      <TeamColumns :board="value" :whose="whose" @write="writing = true" />
    </div>
    <TeamTask v-if="openId" :id="openId" :key="openId" :board="value" @close="close" />
    <NewTeamTask :open="writing" :board="value" @close="writing = false" />
    <AppDialog :open="settings" size="wide" title="Board settings" :description="value.view.board.name" @close="settings = false">
      <SettingsCard title="Board" bare><BoardRows :board="value" @down="settings = false" /></SettingsCard>
    </AppDialog>
  </LoadState>
</template>

<style scoped src="./team.css"></style>
