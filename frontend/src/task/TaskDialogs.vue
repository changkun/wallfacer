<script setup lang="ts">
// The dialogs that change a task, over whatever page asked for them.
import { computed, watch } from 'vue';
import { useTaskStore } from '../stores/tasks';
import { useUiStore } from '../stores/ui';
import EditTaskDialog from './EditTaskDialog.vue';
import HandOverDialog from '../team/HandOverDialog.vue';
import LimitsDialog from './LimitsDialog.vue';
import LookDialog from './LookDialog.vue';

const tasks = useTaskStore();
const ui = useUiStore();
const edited = computed(() => (ui.editTaskId ? tasks.find(ui.editTaskId) : null));
const limited = computed(() => (ui.limitsTaskId ? tasks.find(ui.limitsTaskId) : null));
const looked = computed(() => (ui.lookFirst ? tasks.find(ui.lookFirst.task) : null));
const handedOver = computed(() => (ui.handOverTaskId ? tasks.find(ui.handOverTaskId) : null));
// One that is deleted or left behind in another workspace takes its dialog with
// it, which must not come back with the task.
watch(edited, (task) => { if (!task) ui.editTaskId = null; });
watch(limited, (task) => { if (!task) ui.limitsTaskId = null; });
watch(looked, (task) => { if (!task) ui.lookFirst = null; });
watch(handedOver, (task) => { if (!task) ui.handOverTaskId = null; });
</script>

<template>
  <EditTaskDialog v-if="edited" :key="edited.id" :task="edited" @close="ui.editTaskId = null" />
  <LimitsDialog v-if="limited" :key="limited.id" :task="limited" @close="ui.limitsTaskId = null" />
  <LookDialog v-if="looked && ui.lookFirst" :key="looked.id" :task="looked" :files="ui.lookFirst.files" :message="ui.lookFirst.message" @close="ui.lookFirst = null" />
  <HandOverDialog v-if="handedOver" :key="handedOver.id" :task="handedOver" @close="ui.handOverTaskId = null" />
</template>
