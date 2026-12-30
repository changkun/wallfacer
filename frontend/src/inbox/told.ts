// The server tells the person something in a pop-up, which goes again. The list of what was told
// asks again then.
import { defineStore } from 'pinia';
import { ref } from 'vue';

export const useToldStore = defineStore('told', () => {
  const changes = ref(0);
  return { changes, tell: () => { changes.value++; } };
});
