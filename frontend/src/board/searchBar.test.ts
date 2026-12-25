import { beforeEach, expect, it } from 'vitest';
import { fill, show, stores } from '../../tests/page';
import { useUiStore } from '../stores/ui';
import SearchBar from './SearchBar.vue';

let pinia: ReturnType<typeof stores>;
beforeEach(() => { pinia = stores(); });

it('hands a text with an @ to the search and keeps none of it, also when it is pasted', async () => {
  await show(SearchBar, { pinia });
  const field = document.querySelector('input')!;
  await fill(field, '@greet');
  expect(useUiStore().paletteSeed).toBe('greet');
  expect(field.value).toBe('');
});
