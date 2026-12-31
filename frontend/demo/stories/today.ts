// The small task that is written on the board: how long agents worked today.
import type { Work } from '../agent';
import { added } from '../diff';
import { said } from '../film/words';

export const TODAY = said('Print the hours of today with `agentlog today`.', '用 `agentlog today` 输出今天各项目的运行时长。');

const CODE = `package cli

import (
	"fmt"
	"io"
	"time"

	"example.com/agentlog/internal/entries"
	"example.com/agentlog/internal/report"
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
    { say: said('The week adds up entries by project. A day can use the same sum.', '周报按项目累加记录，当天的运行时长可以用同一个算法。') },
    { write: 'internal/cli/today.go', text: CODE },
    { run: 'make test', about: 'Run all tests', gives: 'go vet ./...\ngo test ./...\nok  \tagentlog/internal/cli\t0.093s\nok  \tagentlog/internal/report\t0.031s' },
  ],
  answer: said('`agentlog today` prints the hours of today, one line for each project. It uses the sum of `agentlog week`.', '`agentlog today` 输出今天的运行时长，每个项目一行，算法与 `agentlog week` 相同。'),
  commit: 'cli: print the hours of today',
  diff: () => added('internal/cli/today.go', CODE),
  evidence: [{ says: said('`agentlog today` prints one line for each project.', '`agentlog today` 为每个项目输出一行。'), by: 'output', run: 'agentlog today', after: 'website       3.50 h\nagentlog      1.25 h' }],
};
