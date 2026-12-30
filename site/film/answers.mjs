// What an agent says in the short films of clips.mjs. A prompt that contains `asked` gets `title`
// when it wants a title. Otherwise it gets `answer`, or, without one, an agent that works until the
// film is over.
export const ANSWERS = [
  { asked: 'tally today', title: 'Hours of today' },
  { asked: 'TypeError: week is undefined', title: 'Report without a week' },
  { asked: 'Leave it out.' },
  { asked: 'tally import' },
  {
    asked: 'How the parts talk',
    title: 'Same entries on two computers',
    answer: `The file and the page are there. What is red in the drawing is missing, in two steps:

\`\`\`\`task Send entries to the server
\`tally serve\` takes the entries that are new on a computer.
\`\`\`\`

\`\`\`\`task Join the entries of two computers
Keep both when they differ. The later correction of an entry counts.
\`\`\`\``,
  },
];
