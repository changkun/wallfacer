// Which columns of a board are narrow strips: those with nothing in them, until they are
// pressed. A phone shows one column at a time, which has its whole width.
import { ref } from 'vue';
import { useMedia } from '../lib/useSize';
import type { Column, Head } from './columns';

export function useFolding(openAll: () => boolean = () => false) {
  const onPhone = useMedia('(max-width: 768px)');
  const opened = ref(new Set<string>());
  return {
    isFolded: (of: Head & Column<unknown>) => !of.all.length && !openAll() && !onPhone.value && !opened.value.has(of.id),
    open: (id: string) => { opened.value.add(id); },
  };
}
