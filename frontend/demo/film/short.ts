// The short films: one for each part of the console. Each begins on its page and shows one thing that is done there.
import { t } from '../../src/i18n';
import { addDays, startOfWeek } from '../../src/lib/days';
import { BACK, control, controlFrom, field, MORE_ACTIONS, MORE_PAGES, part, partWith } from './find';
import { ERROR, ISSUE } from '../stories/arrived';
import { TODAY } from '../stories/today';
import type { Film } from './films';
import { said } from './words';

const REVIEWED = '99999999-9999-4999-8999-999999999999';
const task = (id: string) => `/board?task=${id}`;

export const inbox: Film = {
  at: '/inbox',
  parts: [17],
  async play(stage) {
    await stage.wait(2200);
    await stage.press(control(t('Create task for “{0}”', ISSUE)));
    await stage.wait(1400);
    await stage.press(partWith('.inbox-row a, .list-card__name', 'Export the week as CSV'));
    await stage.wait(1200);
    await stage.write(part('[role="textbox"]', '.reply'), said('Leave it out.', '不用包含。'));
    await stage.wait(300);
    await stage.press(part('.reply .send-button'));
    if (!stage.phone) await stage.seen(control(t('Stop'), '.open-task'));
    await stage.wait(5000);
  },
};

export const board: Film = {
  at: '/board',
  parts: [18],
  async play(stage) {
    await stage.wait(700);
    await stage.press(control(t('New task')));
    await stage.write(part('[role="textbox"]', '[role="dialog"]'), TODAY);
    await stage.wait(400);
    await stage.press(control(t('Add'), '[role="dialog"]'));
    await stage.wait(900);
    if (stage.phone) {
      // A task that nobody waits for is a line there, which opens it.
      await stage.press(partWith('.task-line a', 'agentlog today'));
      await stage.wait(900);
      await stage.press(control(t('Start')));
      await stage.wait(1600);
      await stage.press(BACK);
      await stage.wait(600);
      await stage.show(partWith('.task-line', 'agentlog today'), 'center');
    } else {
      await stage.press(control(t('Start'), '.board .task-card'));
      await stage.wait(2200);
      await stage.press(control(t('View')));
      await stage.press(control(t('List')));
      await stage.wait(500);
      await stage.escape();
    }
    await stage.wait(1800);
  },
};

export const automation: Film = {
  at: '/board',
  parts: [26],
  async play(stage) {
    await stage.wait(800);
    if (stage.phone) await stage.press(MORE_ACTIONS);
    await stage.press(control(t('Automation: off')));
    await stage.wait(500);
    await stage.press(control(t('Start'), '[role="dialog"]'));
    await stage.press(control(t('Merge'), '[role="dialog"]'));
    await stage.wait(900);
    await stage.escape();
    await stage.wait(18_000);
  },
};

export const models: Film = {
  at: '/projects/first?chat=c1111111-1111-4111-8111-111111111111',
  parts: [7],
  async play(stage) {
    await stage.wait(700);
    if (stage.phone) {
      await stage.press(controlFrom(t('Work'), '.bottom-bar'));
      await stage.press(control(t('New task')));
    }
    await stage.press(controlFrom(t('Model'), stage.phone ? '[role="dialog"]' : '.talk__foot'));
    await stage.wait(1100);
    await stage.press(partWith('[role="option"]', 'Sonnet'));
    await stage.wait(1800);
  },
};

export const review: Film = {
  at: task(REVIEWED),
  parts: [18],
  async play(stage) {
    await stage.wait(1000);
    await stage.press(partWith('summary', 'app.js:27'));
    await stage.wait(1700);
    await stage.press(partWith('summary', 'app.js:31'));
    await stage.wait(1900);
    await stage.press(control(t('Fix all')));
    await stage.wait(8000);
  },
};

export const preview: Film = {
  at: `${task(REVIEWED)}&tab=preview`,
  parts: [13],
  async play(stage) {
    await stage.wait(1500);
    if (!stage.phone) await stage.press(control(t('Phone'), '.open-task'));
    await stage.wait(1500);
    await stage.press(control(t('Before'), '.open-task'));
    await stage.wait(700);
    await stage.press(control(t('Start'), '.open-task'));
    await stage.seen(part('.app-page'));
    await stage.wait(3000);
  },
};

export const sync: Film = {
  at: '/shipping',
  parts: [10],
  async play(stage) {
    await stage.wait(1500);
    if (stage.phone) await stage.press(MORE_PAGES);
    await stage.press(controlFrom(t('Sync')));
    await stage.wait(5000);
  },
};

export const shipping: Film = {
  at: '/shipping',
  parts: [10],
  async play(stage) {
    await stage.wait(900);
    await stage.press(control(t('Checks of {0}', 'List the entries of one project')));
    await stage.wait(1900);
    await stage.press(control(t('Release…')));
    await stage.wait(2600);
  },
};

export const errors: Film = {
  at: '/shipping',
  parts: [15],
  async play(stage) {
    await stage.wait(900);
    await stage.press(control(t('Details of {0}', 'TypeError: week is undefined')));
    await stage.wait(1800);
    await stage.press(controlFrom(t('Inbox'), stage.phone ? '.bottom-bar' : '.app-rail'));
    await stage.wait(2200);
    await stage.press(control(t('Create task for “{0}”', ERROR.title)));
    await stage.wait(1200);
    if (stage.phone) await stage.press(controlFrom(t('Board'), '.bottom-bar'));
    else await stage.press(controlFrom(t('Board'), '.app-rail'));
    await stage.wait(2600);
  },
};

export const plan: Film = {
  at: '/plan?spec=specs/core/sync.md',
  parts: [10],
  async play(stage) {
    await stage.wait(1400);
    if (stage.phone) await stage.show(partWith('.md h2, .md h3, h2', 'How'));
    else {
      await stage.press(control(t('View')));
      await stage.wait(300);
      await stage.press(control(t('Map')));
      await stage.wait(500);
      await stage.escape();
    }
    await stage.wait(3500);
  },
};

export const schedule: Film = {
  at: '/schedule?view=week',
  parts: [10],
  async play(stage) {
    await stage.wait(900);
    // The meeting is tomorrow, which is in the next week on the last day of one.
    const turns = startOfWeek(addDays(Date.now(), 1)) > Date.now();
    if (turns) await stage.press(control(t('Next week')));
    if (stage.phone) await stage.press(part(turns ? '.day-strip__day:first-child' : '.day-strip__day.today + .day-strip__day'));
    await stage.press(partWith('.week__entry', 'finance'));
    await stage.wait(2200);
    await stage.escape();
    await stage.press(control(t('Routines')));
    await stage.wait(2400);
  },
};

export const notes: Film = {
  at: '/notes',
  parts: [13],
  async play(stage) {
    await stage.wait(700);
    await stage.press(partWith('.note-row', 'Plan the week'));
    await stage.wait(1500);
    await stage.press(controlFrom(t('Create task')));
    await stage.wait(1800);
    await stage.press(control(t('Transcript')));
    await stage.wait(2600);
  },
};

export const files: Film = {
  at: '/files?file=internal/entries/backup.go&line=13',
  parts: [10],
  async play(stage) {
    await stage.wait(1200);
    if (stage.phone) {
      await stage.write(field(t('Ask about this file')), said('Why ten copies?', '为什么是十份？'));
      await stage.wait(1500);
      return;
    }
    await stage.press(controlFrom(t('Comment on line {0}', 13)));
    await stage.write(field(t('Comment on line {0}', 13)), said('Let people choose how many.', '让用户自己选择数量。'));
    await stage.wait(300);
    await stage.press(control(t('Send'), '.comment-form'));
    await stage.wait(2600);
  },
};

export const whiteboard: Film = {
  at: '/whiteboard',
  parts: [18],
  async play(stage) {
    await stage.wait(1400);
    if (stage.phone) await stage.press(MORE_ACTIONS);
    await stage.press(control(t('Tasks')));
    await stage.wait(1000);
    await stage.press(control(t('Send')));
    await stage.seen(control(t('Start'), '.change'), 20_000);
    await stage.wait(3500);
  },
};

export const agents: Film = {
  at: '/settings?tab=agents&workflow=careful-change',
  parts: [10],
  async play(stage) {
    await stage.wait(1200);
    await stage.press(partWith('.step-row', 'Tester'));
    await stage.wait(1200);
    await stage.press(controlFrom(t('Order')));
    await stage.wait(600);
    await stage.press(partWith('[role="option"]', t('Handoffs')));
    await stage.wait(2200);
  },
};

export const search: Film = {
  at: '/board',
  parts: [11],
  async play(stage) {
    await stage.wait(700);
    if (stage.phone) await stage.press(MORE_PAGES);
    await stage.press(controlFrom(t('Search'), stage.phone ? 'body' : '.app-rail'));
    await stage.write(part('.palette-field'), 'export');
    await stage.wait(1600);
    await stage.press(partWith('.palette-panel [role="row"]', 'Export the week as CSV'));
    await stage.wait(2600);
  },
};

export const terminal: Film = {
  at: '/board',
  parts: [10],
  async play(stage) {
    await stage.wait(700);
    if (stage.phone) await stage.press(MORE_ACTIONS);
    await stage.press(control(t('Terminal')));
    await stage.seen(part('.terminal-screen .xterm-rows'));
    await stage.wait(700);
    await stage.type(part('.terminal-screen textarea'), 'go test ./...\n');
    await stage.wait(4500);
  },
};

export const usage: Film = {
  at: '/settings?tab=analytics',
  parts: [9],
  async play(stage) {
    await stage.wait(1500);
    await stage.press(controlFrom(t('Details')));
    await stage.wait(800);
    await stage.show(controlFrom(t('Details')));
    await stage.wait(2600);
  },
};

export const phone: Film = {
  at: '/inbox',
  parts: [13],
  async play(stage) {
    await stage.wait(1000);
    await stage.press(partWith('.inbox-row a, .list-card__name', 'Export the week as CSV'));
    await stage.wait(1900);
    await stage.press(BACK);
    await stage.wait(700);
    await stage.press(controlFrom(t('Board'), '.bottom-bar'));
    await stage.wait(2600);
  },
};
