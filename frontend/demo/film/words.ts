import { language } from '../../src/i18n';

/** What a person writes in a film, in the language of the page. */
export const said = (en: string, zh: string) => (language === 'zh' ? zh : en);
