// Chinese (Simplified), for each English text of the console. There is one table for each folder,
// one for what several folders have, and one for the sentences of the server. How to
// write a text is in docs/internals/languages.md, and the terms are in specs/shared/languages.md.
import { answers } from './answers';
import { api } from './api';
import { lib } from './lib';
import { settings } from './settings';
import { shared } from './shared';
import { shell } from './shell';
import { stores } from './stores';
import { ui } from './ui';

export const zh: Record<string, string> = { ...shared, ...answers, ...api, ...lib, ...settings, ...shell, ...stores, ...ui };
