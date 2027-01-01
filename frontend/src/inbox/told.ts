// The server tells the person something, in a pop-up that goes again or as one more thing that
// waits. The list of what was told and the Inbox ask again then.
import { defineStore } from 'pinia';
import { ref } from 'vue';

export const useToldStore = defineStore('told', () => {
  const changes = ref(0);
  return { changes, tell: () => { changes.value++; } };
});
