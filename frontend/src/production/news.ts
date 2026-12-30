// The server tells over the stream of the tasks that what is wrong in production is not as it was.
// Whoever shows something of that asks again then.
import { defineStore } from 'pinia';
import { ref } from 'vue';

export const useProductionNews = defineStore('productionNews', () => {
  const changes = ref(0);
  return { changes, tell: () => { changes.value++; } };
});
