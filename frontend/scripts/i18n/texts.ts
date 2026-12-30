// What in a template is a text that a person reads.

/** Whether there are words in it. */
export const isText = (text: string) => /\p{L}/u.test(text);

/** The attributes of HTML that are read or heard. Our own parts take the first ones too. */
const OF_ALL = new Set(['title', 'label', 'placeholder', 'alt', 'aria-label', 'aria-description', 'aria-roledescription', 'aria-valuetext', 'aria-placeholder']);

/** What our own parts take as a text besides. */
const OF_PARTS = new Set(['about', 'description', 'failed', 'help', 'leave', 'line', 'list-label', 'more', 'never', 'none', 'note', 'undo', 'verb', 'zero']);

/** Those whose name is that of something else at another part. */
const OF_ONE_PART: Record<string, string[]> = {
  ChangedSetting: ['value'], ConversationView: ['start'], DayChart: ['unit'], FigureTable: ['of'], LineGroup: ['name'], NumberSetting: ['name'], OpenRow: ['name'], OverviewRow: ['name'],
  PanelRow: ['facts'], SelectButton: ['row'], ShipSettings: ['of'],
};

const isOwnPart = (tag: string) => /^[A-Z]/.test(tag);

export const isTextProp = (tag: string, name: string) => OF_ALL.has(name) || (isOwnPart(tag) && (OF_PARTS.has(name) || !!OF_ONE_PART[tag]?.includes(name)));

/** What is drawn beside a text. */
export const GRAPHICS = new Set(['AppIcon', 'LogoMark', 'MarkTile', 'StateGlyph', 'PersonMark', 'BrandMark', 'GroupMark', 'img', 'svg', 'br', 'hr']);

/** What is pressed or filled in beside a text, and has a name of its own. */
export const CONTROLS = new Set(['button', 'input', 'select', 'textarea', 'AppMenu', 'AppSelect', 'AppSwitch']);
