// The notes of the workspace, each one a folder as the server writes it: one that an
// agent wrote up, one that is only typed, and one whose write-up failed.
import { mkdirSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { TASK } from '../ids.mjs';
import { dateOf, day } from './clock.mjs';

const SAID = [
  [4, 'Changkun', 'Let us look at the export first. Two teams asked for it this week.'],
  [15, 'Jonas', 'It works, but it only prints the week. Finance wants whole months.'],
  [31, 'Changkun', 'Then we need a report for a month as well. And it has to add up to the same hours.'],
  [52, 'Jonas', 'I can see on the page which project an agent is working on, but not in the terminal.'],
  [64, 'Changkun', 'Good point. The prompt of the shell would be the right place for that.'],
  [83, 'Ines', 'What about two computers? I had runs of my agents twice on Monday.'],
  [97, 'Changkun', 'That is bigger. Somebody has to write down which computer wins before we build anything.'],
  [118, 'Ines', 'I can test it with my two laptops once there is a plan.'],
  [131, 'Jonas', 'And please let us keep the file as it is. I edit it by hand.'],
];
const clock = (s) => `0:${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`;

const NOTES = [
  {
    title: 'Plan the week', at: day(1, '09:00'), people: ['Changkun', 'Jonas', 'Ines'], said: SAID,
    event: { calendar: 'own', uid: 'week', title: 'Plan the week', minutes: 45, place: 'Room 2' },
    text: `## Summary

- The export of a week works. Finance needs whole months, with the same hours as the weeks.
- The page shows which project an agent is working on. The terminal does not.
- Entries appeared twice for somebody whose agents work on two computers.

## Decisions

- The file of the entries stays one that can be edited by hand.

## Open questions

- Which computer wins when both have changed the same entry?

## To do

- Jonas: Show the running project in the prompt of the shell
- Entries that are there twice
- Report of the month
- Export the week as CSV
- Ines: Test with two laptops

## My notes

Ask Ines for the file with the entries that are there twice.`,
    proposals: [
      { id: 'p1', kind: 'task', title: 'Show the running project in the prompt of the shell', prompt: 'Add `agentlog prompt`, which prints the project that an agent is working on and for how long, short enough for the prompt of a shell. It prints nothing while nothing is running, and it has to answer at once because a shell calls it before each line.', for: 'Jonas', source: 'The prompt of the shell would be the right place for that.', found: true },
      { id: 'p2', kind: 'spec', title: 'Entries that are there twice', prompt: 'Write down how entries of two computers are put together: how an entry is recognized, which computer wins, and what a person sees when both have changed the same one.', source: 'Somebody has to write down which computer wins before we build anything.', found: true, same: { kind: 'spec', id: 'specs/core/sync.md', title: 'Entries on two computers' } },
      { id: 'p3', kind: 'task', title: 'Report of the month', prompt: 'Add `agentlog month`.', source: 'Then we need a report for a month as well.', found: true, task: TASK.month },
      { id: 'p4', kind: 'task', title: 'Export the week as CSV', prompt: 'Add `agentlog export`.', source: 'Let us look at the export first.', found: true, task: TASK.csv },
      { id: 'p5', kind: 'task', title: 'Test with two laptops', prompt: 'Try the entries on two computers.', for: 'Ines', source: 'I can test it with my two laptops once there is a plan.', found: true, dismissed: true },
    ],
    state: 'done',
  },
  {
    title: 'Look at the release together', at: day(0, '16:30'), people: ['Changkun', 'Jonas'], text: '',
    event: { calendar: 'own', uid: 'release', title: 'Look at the release together', minutes: 30, place: 'Room 2' },
    brief: {
      state: 'done', since: day(0, '16:10'), from: [{ id: `${dateOf(day(1, '09:00'))}-plan-the-week`, title: 'Plan the week', at: day(1, '09:00') }],
      text: `Changkun and Jonas go through the notes of 0.9 and decide whether the export waits for 1.0.

## Decided last time

- The file of the entries stays one that can be edited by hand.

## Promised

- **Export the week as CSV**: done and on \`main\`.
- **Report of the month**: in the backlog, nobody has begun.
- Jonas wanted the running project in the prompt of the shell. There is no task for it yet.

## Landed since

- Rounding of the weekly report
- Export as CSV

## Still open

- Which computer wins when both have changed the same entry?`,
    },
  },
  { title: 'Ideas for 1.0', at: day(1, '16:20'), people: [], text: 'What a first version for everybody still lacks:\n\n- An installer that needs no Go\n- A page that shows **how an agent calls it**, with an example\n- Fewer words in `agentlog help`' },
  { title: 'Call with finance', at: day(6, '14:00'), people: ['Mr. Okafor', 'Changkun'], text: 'Finance divides the costs of the agents among the teams. For this it needs one line for each day and project, and the hours with two decimals.\n\nMr. Okafor opens the file in a German Excel, so the comma is a problem.', state: 'failed', problem: 'limit' },
];

export function writeNotes(store, workspace) {
  for (const { title, text, at, people, said, event, brief, proposals = [], state = '', problem } of NOTES) {
    const folder = join(store, 'notes', `${dateOf(at)}-${title.toLowerCase().replace(/[^a-z0-9]+/g, '-')}`);
    mkdirSync(folder, { recursive: true });
    writeFileSync(join(folder, 'note.md'), `# ${title}\n\n${text}\n`);
    if (said) writeFileSync(join(folder, 'transcript.md'), `${said.map(([s, who, what]) => `[${clock(s)}] **${who}:** ${what}`).join('\n\n')}\n`);
    const { minutes, ...from } = event ?? {};
    writeFileSync(join(folder, 'note.json'), JSON.stringify({
      at, people,
      ...(event && { event: { ...from, start: at, end: new Date(at.getTime() + minutes * 60_000) } }),
      ...(brief && { brief }),
      write_up: { state, ...(problem && { problem }) },
      proposals: proposals.map((p) => (p.same ? { ...p, same: { ...p.same, folder: workspace } } : p)),
    }, null, 2));
  }
}
