// What has a type of its own, beside the scale in frontend/src/styles/tokens.css, and why. The rule
// about sizes and weights in inspect.mjs leaves out these and nothing else.
export const OWN_TYPE = [
  { where: '.xterm', why: 'A terminal is a grid of letters, whose size decides how many columns a program gets.' },
  { where: '.excalidraw', why: 'The whiteboard is a program of others with controls of its own, and what is drawn has the size that its writer chose.' },
  { where: '.mark-tile, .person', why: 'The letter in the mark of a name is a drawing, and is as large as the mark.' },
];
