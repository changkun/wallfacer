// The words of the sign-in with a code, in English and Chinese: the person reads
// them beside the page of latere.ai, which is in the language of the browser.
// The rest of the console is in English.
import { en } from './en';
import { zh } from './zh';

export function useT() {
  const words = navigator.language.toLowerCase().startsWith('zh') ? zh : en;
  return (key: string): string => words[key] ?? key;
}
