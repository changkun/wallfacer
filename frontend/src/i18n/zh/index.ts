// Chinese (Simplified), for each English text of the console. There is one table for each folder,
// one for what several folders have, and one for the sentences of the server. How to
// write a text is in docs/internals/languages.md, and the terms are in specs/shared/languages.md.
import { agents } from './agents';
import { analytics } from './analytics';
import { answers } from './answers';
import { api } from './api';
import { attachments } from './attachments';
import { board } from './board';
import { chat } from './chat';
import { comments } from './comments';
import { demo } from './demo';
import { docs } from './docs';
import { files } from './files';
import { hooks } from './hooks';
import { inbox } from './inbox';
import { landing } from './landing';
import { lib } from './lib';
import { models } from './models';
import { notes } from './notes';
import { plan } from './plan';
import { preview } from './preview';
import { production } from './production';
import { projects } from './projects';
import { recording } from './recording';
import { routines } from './routines';
import { rules } from './rules';
import { schedule } from './schedule';
import { server } from './server';
import { settings } from './settings';
import { shared } from './shared';
import { shell } from './shell';
import { shipping } from './shipping';
import { steps } from './steps';
import { stores } from './stores';
import { task } from './task';
import { team } from './team';
import { terminal } from './terminal';
import { ui } from './ui';
import { whiteboard } from './whiteboard';

export { answers };

export const zh: Record<string, string> = {
  ...shared, ...answers, ...agents, ...analytics, ...api, ...attachments, ...board, ...chat, ...comments, ...demo, ...docs, ...files, ...hooks,
  ...inbox, ...landing, ...lib, ...models, ...notes, ...plan, ...preview, ...production, ...projects, ...recording, ...routines, ...rules,
  ...schedule, ...server, ...settings, ...shell, ...shipping, ...steps, ...stores, ...task, ...team, ...terminal, ...ui, ...whiteboard,
};
