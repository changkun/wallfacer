// The name of what a line of code begins to define: the function, or the type around it.
// Git writes such a line above each part of a patch, as it stands in the file.

const NAME = String.raw`([\p{L}_$][\p{L}\d_$]*(?:(?:\.|::)[\p{L}_$~][\p{L}\d_$]*)*)`;
const BEFORE = 'export|default|declare|public|private|protected|internal|static|final|abstract|sealed|open|override|async|unsafe|const|extern|inline|virtual|partial|data|suspend';
const KEYWORD = 'function|func|fn|def|fun|sub|proc|class|struct|interface|trait|impl|enum|type|module|namespace|object|record|protocol|extension';

/** "export async function name", "func (s *Server) name", "impl<T> name", "class name". */
const DEFINED = new RegExp(String.raw`^\s*(?:(?:${BEFORE}|pub(?:\([^)]*\))?)\s+)*(?:${KEYWORD})\b\s*(?:\*|<[^>]*>|\([^)]*\))?\s*${NAME}`, 'u');
/** "const name = (a) =>", "const name = async function". */
const HELD = new RegExp(String.raw`^\s*(?:export\s+)?(?:const|let|var)\s+${NAME}[^=]*=\s*(?:async\s*)?(?:function\b|[\w$]+\s*=>|(?:<.*>)?\(.*\)[^=]*=>)`, 'u');
/** "static int name(", where the language has no word for a function. */
const TYPED = new RegExp(String.raw`^(?:[\w:<>,*&\[\]~]+[\s*&]+)+${NAME}\s*\(`, 'u');
/** "name() {" of a shell. */
const SHELL = new RegExp(String.raw`^([\w-]+)\s*\(\)`, 'u');

const WORDS = /\.(md|mdx|markdown|txt|rst|adoc|org|tex|html?)$/i;
const WITHOUT_KEYWORD = /\.(c|h|cc|cpp|cxx|hh|hpp|hxx|m|mm|java|cs|ino|glsl)$/i;
const OF_SHELL = /\.(sh|bash|zsh)$/i;

export function definitionIn(line: string, path: string): string {
  if (WORDS.test(path)) return ''; // "Type names are …" begins a sentence there
  const found = DEFINED.exec(line) ?? HELD.exec(line)
    ?? (WITHOUT_KEYWORD.test(path) ? TYPED.exec(line) : null) ?? (OF_SHELL.test(path) ? SHELL.exec(line) : null);
  return found?.[1] ?? '';
}
