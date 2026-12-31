// From a wish to a release: a question, the task that comes of it, the work of an agent, a comment on a
// line, the merge and the version.
import { t } from '../../src/i18n';
import { COMMENT, LINE, QUESTION, TITLE } from '../stories/ask';
import { BACK, control, controlFrom, field, MORE_PAGES, part, partOf, partWith } from './find';
import type { Film } from './films';
import type { Stage } from './stage';

const main = (stage: Stage) => (stage.phone ? 'body' : '.open-task');

export const ship: Film = {
  at: '/projects/first?chat=new',
  parts: [18, 14, 21, 5, 18],
  async play(stage) {
    await stage.write(field(t('Message')), QUESTION);
    await stage.wait(300);
    await stage.press(controlFrom(t('Send'), '.talk__foot'));

    const start = control(t('Start'), '.proposed');
    await stage.seen(start, 20_000);
    await stage.wait(2200);
    await stage.press(start);

    await stage.wait(500);
    await stage.press(partWith('.proposed a', TITLE));
    stage.part();
    await stage.press(controlFrom(t('Activity'), '.open-task'));
    const merge = control(t('Merge'), main(stage));
    await stage.seen(merge, 30_000);
    await stage.wait(900);

    stage.part();
    await stage.press(controlFrom(t('Changes'), '.open-task'));
    if (stage.phone) await stage.press(partWith('.diff-file__name', 'remind.go'));
    const line = partOf('.diff-line', LINE, '.diff-line__add');
    await stage.press(line);
    await stage.write(field(t('Comment on line {0}', 12)), COMMENT);
    await stage.wait(300);
    await stage.press(control(t('Comment'), '.comment-form'));
    await stage.press(part('.reply .send-button'));
    await stage.wait(1200);
    await stage.seen(merge, 30_000);
    await stage.reach(partWith('.diff-line', 'TALLY_LONG'));
    await stage.wait(2200);

    stage.part();
    await stage.press(merge);
    await stage.seen(partWith('.open-task', t('Merged')), 12_000);
    await stage.wait(900);

    stage.part();
    if (stage.phone) {
      await stage.press(BACK); // to the project, and from there to all of them
      await stage.press(BACK);
      await stage.press(MORE_PAGES);
      await stage.press(controlFrom(t('Shipping')));
    } else await stage.press(controlFrom(t('Shipping'), '.app-rail'));
    await stage.wait(1000);
    await stage.press(control(t('Release…')), 15_000);
    await stage.wait(1500);
    await stage.press(controlFrom(t('Release {0}', 'v'), '[role="dialog"]'));
    await stage.seen(part('.release'), 10_000);
    await stage.wait(9500);
  },
};
