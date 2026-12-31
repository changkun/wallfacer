// The small task that is written on the board: the hours of today.
import type { Work } from '../agent';
import { added } from '../diff';
import { said } from '../film/words';

export const TODAY = said('Print the hours of today with `tally today`.', '用 `tally today` 输出今天的工时。');

const CODE = `package cli

import (
	"fmt"
	"io"
	"time"

	"tally/internal/entries"
	"tally/internal/report"
)

// today prints the hours of the day, one line for each project.
func today(out io.Writer, store *entries.Store, now time.Time) {
	for _, row := range report.Day(store.All(), now) {
		fmt.Fprintf(out, "%-12s %5.2f h\\n", row.Project, row.Total.Hours())
	}
}
`;

export const today: Work = {
  steps: [
    { read: 'internal/cli/week.go' }, { read: 'internal/report/week.go' },
    { say: said('The week adds up entries by project. A day can use the same sum.', '周报按项目累加记录，当天的工时可以用同一个算法。') },
    { write: 'internal/cli/today.go', text: CODE },
    { run: 'make test', about: 'Run all tests', gives: 'go vet ./...\ngo test ./...\nok  \ttally/internal/cli\t0.093s\nok  \ttally/internal/report\t0.031s' },
  ],
  answer: said('`tally today` prints the hours of today, one line for each project. It uses the sum of `tally week`.', '`tally today` 输出今天的工时，每个项目一行，算法与 `tally week` 相同。'),
  commit: 'cli: print the hours of today',
  diff: () => added('internal/cli/today.go', CODE),
  evidence: [{ says: said('`tally today` prints one line for each project.', '`tally today` 为每个项目输出一行。'), by: 'output', run: 'tally today', after: 'website       3.50 h\ntally         1.25 h' }],
};
