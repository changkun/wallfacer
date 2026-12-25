// The task of the film, from its text to its commit. agent.mjs does the work
// and record.mjs types what the person writes, so both read it from here.

export const PROMPT = `\`tally list website\` should print only the entries of that project.

Add a test with two projects.`;
export const TITLE = 'List the entries of one project';
export const COMMENT = 'Say so when the project has no entries.';

/** The line that gets the comment. */
export const COMMENTED = 'if len(args) > 0 && e.Project != args[0] {';

const LIST = `func list(_ []string, out io.Writer) error {
	store, err := open()
	if err != nil {
		return err
	}
	for _, e := range store.All() {
`;
const LIST_OF_ONE = `// list prints all entries, or those of the project that args name.
func list(args []string, out io.Writer) error {
	store, err := open()
	if err != nil {
		return err
	}
	for _, e := range store.All() {
		${COMMENTED}
			continue
		}
`;
const PRINTS = 'e.Length(time.Now()).Round(time.Minute), e.Note)\n';

const TEST = `package cli

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
)

func TestListOfOneProject(t *testing.T) {
	t.Setenv("TALLY_FILE", filepath.Join(t.TempDir(), "entries.json"))
	for _, project := range []string{"website", "books", "website"} {
		if err := start([]string{project}, io.Discard); err != nil {
			t.Fatal(err)
		}
	}
	var out strings.Builder
	if err := list([]string{"website"}, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); strings.Count(got, "website") != 2 || strings.Contains(got, "books") {
		t.Errorf("list website printed\\n%s", got)
	}
}
`;
const TEST_OF_NONE = `
func TestListOfAProjectWithoutEntries(t *testing.T) {
	t.Setenv("TALLY_FILE", filepath.Join(t.TempDir(), "entries.json"))
	if err := list([]string{"garden"}, io.Discard); err == nil {
		t.Error("list garden said nothing")
	}
}
`;

// A step as in seed/tasks.mjs. 'edit' and 'write' change the file, 'run' runs
// the command, and what a step says after a run may contain its output.
const CLI = 'internal/cli/cli.go';
const CLI_TEST = 'internal/cli/list_test.go';
export const TURNS = [
  {
    cost: 0.31,
    steps: [
      ['say', 'I will look at how the command reads its words.'],
      ['read', CLI],
      ['say', '`list` ignores the words after it. It has to compare the project of each entry with the first one.'],
      ['edit', CLI, LIST, LIST_OF_ONE],
      ['write', CLI_TEST, TEST],
      ['run', 'go test ./internal/cli', 'Run the tests of the command line'],
      ['say', (passed) => `The new test passes: \`${passed}\`. The list of commands should say it, too.`],
      ['edit', 'docs/usage.md', '| `tally list` | Prints all entries. |', '| `tally list [project]` | Prints all entries, or those of one project. |'],
      ['run', 'go test ./...', 'Run all tests'],
    ],
    answer: '`tally list website` prints only the entries of that project. Without a name it still prints all of them.\n\nThe new test has two projects, and all tests pass.',
  },
  {
    cost: 0.12,
    steps: [
      ['edit', CLI, '\tfor _, e := range store.All() {\n\t\tif len', '\tprinted := 0\n\tfor _, e := range store.All() {\n\t\tif len'],
      ['edit', CLI, `${PRINTS}\t}\n\treturn nil\n`, `${PRINTS}\t\tprinted++\n\t}\n\tif len(args) > 0 && printed == 0 {\n\t\treturn fmt.Errorf("there are no entries for %q", args[0])\n\t}\n\treturn nil\n`],
      ['write', CLI_TEST, TEST + TEST_OF_NONE],
      ['run', 'go test ./...', 'Run all tests'],
    ],
    answer: '`tally list` now says so when the project has no entries. A second test checks it, and all tests pass.',
  },
];

export const PHASES = [
  {
    title: 'Print the entries of one project', summary: 'tally list takes the name of a project and leaves out the entries of all others.',
    tools_used: ['Read', 'Edit', 'Write', 'Bash'], commands: ['go test ./internal/cli', 'go test ./...'],
    actions: ['Changed internal/cli/cli.go', 'Added a test with two projects', 'Changed docs/usage.md'],
  },
  {
    title: 'Say when there are none', summary: 'A project without entries gets an answer of its own.',
    tools_used: ['Edit', 'Write', 'Bash'], commands: ['go test ./...'],
    actions: ['Changed internal/cli/cli.go', 'Added a test with a project that has no entries'],
  },
];

export const COMMIT = `internal/cli: list the entries of one project

tally list takes the name of a project and prints only its entries. It
says so when there are none, since an empty answer looks like a mistake.`;
