import { createWebHistory } from 'vue-router';
import { speak } from './i18n';

// The files of the console look up texts while they load, so the language comes before them.
async function open() {
  await speak();
  const { start } = await import('./main');
  await start(createWebHistory());
}

void open();
