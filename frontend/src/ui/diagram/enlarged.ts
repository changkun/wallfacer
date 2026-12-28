import { shallowRef } from 'vue';
import type { Shown } from './frames';

/** The diagram that is shown over the page; see EnlargedDiagram.vue. */
export const enlarged = shallowRef<Shown | null>(null);
