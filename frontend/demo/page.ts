// The first thing that runs. The demo and the console look up texts while they load, so the
// language comes before them, and the storage that has it.
import { LANGUAGE_KEY, speak } from '../src/i18n';
import { replaceStorage } from './storage';

async function open() {
  replaceStorage();
  const lang = new URLSearchParams(location.search).get('lang');
  if (lang) localStorage.setItem(LANGUAGE_KEY, lang);
  await speak();
  await import('./main');
}

void open();
