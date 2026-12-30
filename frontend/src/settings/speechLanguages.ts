// The languages that the models of Whisper know, by their names in the language of the console.
import { language, LANGUAGES } from '../i18n';
const CODES = [
  'af am ar as az ba be bg bn bo br bs ca cs cy da de el en es et eu fa fi fo fr gl gu ha he hi hr ht hu hy id is it ja jw ka kk km kn ko la lb ln lo',
  'lt lv mg mi mk ml mn mr ms mt my ne nl nn no oc pa pl ps pt ro ru sa sd si sk sl sn so sq sr su sv sw ta te tg th tk tl tr tt uk ur uz vi yi yo yue zh',
].join(' ').split(' ');

export function languages(): { value: string; label: string }[] {
  const names = new Intl.DisplayNames(LANGUAGES[language].dates, { type: 'language' });
  return CODES.map((value) => ({ value, label: names.of(value) ?? value })).sort((a, b) => a.label.localeCompare(b.label, LANGUAGES[language].dates));
}
