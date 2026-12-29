// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package parts_test

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"latere.ai/x/wallfacer/internal/parts"
)

// split is a plan as a lead writes it.
const split = `{
  "why": "Import and export share only\n the format, so that comes first.",
  "parts": [
    {"name": "format", "do": "Write the fields as types.", "done": ["Each field has a type"]},
    {"name": "old-files", "do": "Find every place that reads the old file.", "reads": true, "size": "small"},
    {"name": "import", "do": "Read the file.", "done": ["A file of version 1 opens", " A broken file\n is refused "], "after": ["format"]},
    {"name": "export", "do": "Write the file.", "done": ["It can be imported"], "after": ["format"], "review": "consensus", "agent": "writer"}
  ],
  "cancel": []
}`

// lead is a task with these parts.
func lead(present ...parts.Present) parts.Lead {
	return parts.Lead{
		Parts:   present,
		Agents:  []parts.Agent{{Name: "implement"}, {Name: "writer"}, {Name: "critic", Reads: true}},
		Methods: []string{"one", "consensus", "debate"}, NotHere: []string{"debate"},
	}
}

func part(state parts.State, name string, after ...string) parts.Present {
	return parts.Present{
		State: state, Name: name, Do: "Do " + name, Done: []string{name + " holds"}, After: after, Review: "one", Agent: "implement",
	}
}

func taken(t *testing.T, content string, lead parts.Lead) parts.Plan {
	t.Helper()
	plan, mistakes := parts.Take(content, lead)
	if len(mistakes) > 0 {
		t.Fatalf("refused: %q", mistakes)
	}
	return plan
}

func TestTake(t *testing.T) {
	t.Parallel()
	want := parts.Plan{
		Why: "Import and export share only the format, so that comes first.",
		Parts: []parts.Part{
			{Name: "format", Do: "Write the fields as types.", Done: []string{"Each field has a type"}, Review: "one", Agent: "implement"},
			{Name: "old-files", Do: "Find every place that reads the old file.", Reads: true, Size: parts.Small, Agent: "implement"},
			{Name: "import", Do: "Read the file.", Done: []string{"A file of version 1 opens", "A broken file is refused"}, After: []string{"format"}, Review: "one", Agent: "implement"},
			{Name: "export", Do: "Write the file.", Done: []string{"It can be imported"}, After: []string{"format"}, Review: "consensus", Agent: "writer"},
		},
	}
	for name, content := range map[string]string{
		"as it is":               split,
		"in a fence":             "```json\n" + split + "\n```\nI wait now.",
		"with broken lines":      strings.ReplaceAll(split, `\n`, "\n"),
		"with names in capitals": strings.ReplaceAll(split, `"do"`, `"Do"`),
	} {
		if got := taken(t, content, lead()); !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", name, got, want)
		}
	}
}

// What the lead leaves out of a part that is there stays as it was.
func TestTake_APartThatIsThere(t *testing.T) {
	t.Parallel()
	queued, begun := part(parts.Queued, "export", "format"), part(parts.Working, "import", "format")
	queued.Review, begun.Size = "consensus", parts.Small
	there := lead(part(parts.Done, "format"), queued, begun, part(parts.Cancelled, "docs"))

	plan := taken(t, `{"parts": [{"name": "import", "do": "Use commas."}, {"name": "export", "done": ["It opens"], "after": [], "reads": false}], "cancel": ["docs"]}`, there)
	changed := begun.Part
	changed.Do = "Use commas."
	freed := queued.Part
	freed.Done, freed.After = []string{"It opens"}, nil
	if want := (parts.Plan{Parts: []parts.Part{changed, freed}}); !reflect.DeepEqual(plan, want) {
		t.Errorf("\n got %+v\nwant %+v", plan, want)
	}
	if queued.Done[0] != "export holds" || queued.After[0] != "format" {
		t.Errorf("the part that was there has changed: %+v", queued)
	}

	plan = taken(t, `{"parts": [{"name": "export", "reads": true}], "cancel": [" import ", "import"]}`, there)
	if got := plan.Parts[0]; !got.Reads || got.Review != "" {
		t.Errorf("a part that only reads now has the review %q", got.Review)
	}
	if want := []string{"import"}; !slices.Equal(plan.Cancel, want) {
		t.Errorf("cancels %q, want %q", plan.Cancel, want)
	}
}

// A part that is blocked, has failed or was stopped can go on with another agent or model.
func TestTake_AnotherAgentForAHaltedPart(t *testing.T) {
	t.Parallel()
	halted := part(parts.Halted, "import", "format")
	halted.Size = parts.Small
	there := lead(part(parts.Done, "format"), halted)
	want := halted.Part
	for _, tt := range []struct{ says, agent, size string }{
		{`"agent": "writer"`, "writer", parts.Small},
		{`"size": ""`, "implement", ""},
		{`"agent": "writer", "size": "", "do": "Do import", "after": ["format"], "review": "one"`, "writer", ""},
	} {
		want.Agent, want.Size = tt.agent, tt.size
		if got := taken(t, plan(`"name": "import", `+tt.says), there).Parts; !reflect.DeepEqual(got, []parts.Part{want}) {
			t.Errorf("%s:\n got %+v\nwant %+v", tt.says, got, want)
		}
	}
}

// A part can be cancelled when what waits for it goes as well or waits for it no more.
func TestTake_NobodyIsLeftBehind(t *testing.T) {
	t.Parallel()
	there := lead(part(parts.Working, "a"), part(parts.Queued, "b", "a"), part(parts.Working, "c", "a"), part(parts.Queued, "d", "c"), part(parts.Cancelled, "e", "a"))
	if got := taken(t, `{"cancel": ["a", "b"]}`, there).Cancel; !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("cancels %q", got)
	}
	if got := taken(t, `{"parts": [{"name": "b", "after": ["c"]}], "cancel": ["a"]}`, there).Cancel; !slices.Equal(got, []string{"a"}) {
		t.Errorf("cancels %q", got)
	}
}

// refusals are all sentences that a lead can hear, each alone.
var refusals = map[string]struct {
	plan string
	lead parts.Lead
	want string
}{
	"no JSON": {`{"parts": [
		{"name": "a"}
		{"name": "b"}]}`, lead(), `The plan could not be read: line 3: invalid character '{' after array element (expecting ',' or ']').`},
	"half of the JSON":            {"{\"parts\": [\n{\"name\": \"a\",\n", lead(), "The plan could not be read: line 2: the JSON ends too early."},
	"a line after broken ones":    {"{\"why\": \"" + strings.Repeat("a\n", 30) + "\",\n\"cancel\": 1,\n\"parts\":\n[\n]\n}", lead(), `The plan could not be read: line 32: "cancel" has to be a list.`},
	"a line in a fence":           {"```json\n{\n\"parts\": {}}\n```", lead(), `The plan could not be read: line 3: "parts" has to be a list.`},
	"a list as the plan":          {`[]`, lead(), "The plan could not be read: line 1: the plan has to be an object."},
	"a text in place of a list":   {`{"parts": [{"name": "a", "done": "It holds"}]}`, lead(), `The plan could not be read: line 1: "done" has to be a list.`},
	"a number in place of a text": {`{"parts": [{"name": "a", "done": [1]}]}`, lead(), `The plan could not be read: line 1: each entry of "done" has to be a text.`},
	"a text in place of a switch": {`{"parts": [{"name": "a", "reads": "yes"}]}`, lead(), `The plan could not be read: line 1: "reads" has to be true or false.`},

	"nothing":         {"", lead(), "The plan is empty."},
	"neither of both": {`{"why": "So.", "parts": [], "cancel": []}`, lead(), "The plan is empty."},

	"an unknown field": {`{"tasks": [{"name": "a"}]}`, lead(), `There is no field "tasks" in the plan. There are: "why", "parts", "cancel".`},
	"an unknown field of a part": {plan(changes("a"), `"name": "b", "do": "B", "reads": true, "depends_on": ["a"]`), lead(),
		`There is no field "depends_on" in "b". There are: "name", "do", "done", "after", "reads", "size", "review", "agent".`},

	"one part":          {plan(changes("a")), lead(), "No two parts can run at the same time. Do it yourself, or split it so that two can."},
	"one after another": {plan(changes("a"), changes("b", "a"), changes("c", "b")), lead(), "No two parts can run at the same time. Do it yourself, or split it so that two can."},
	"too many": {plan(slices.Collect(func(yield func(string) bool) {
		for i := range 24 {
			if !yield(changes(fmt.Sprint("p", i))) {
				return
			}
		}
	})...), lead(), "The plan has 24 parts. One file can have 20."},

	"too many, and nothing else is looked at": {plan(slices.Repeat([]string{`"name": "A B"`}, 21)...), lead(), "The plan has 21 parts. One file can have 20."},

	"a bad name":           {plan(changes("Import CSV"), changes("b")), lead(), `"Import CSV" cannot be a name. Use 1 to 40 of the characters a–z, 0–9 and "-".`},
	"no name":              {plan(`"do": "A", "done": ["A"]`, changes("b")), lead(), `"" cannot be a name. Use 1 to 40 of the characters a–z, 0–9 and "-".`},
	"a long name":          {plan(changes(strings.Repeat("x", 100)), changes("b")), lead(), `"` + strings.Repeat("x", 60) + `…" cannot be a name. Use 1 to 40 of the characters a–z, 0–9 and "-".`},
	"the name of the lead": {plan(changes("lead"), changes("b")), lead(), `"lead" is the name of the agent that splits the work. Use another one.`},
	"a name three times":   {plan(changes("a"), changes("a"), changes("a")), lead(), `Two parts have the name "a".`},
	"a part that is done":  {plan(changes("a")), lead(part(parts.Done, "a")), `"a" is done and cannot change. Add a part with another name.`},
	"a cancelled part":     {plan(changes("a")), lead(part(parts.Cancelled, "a")), `"a" was cancelled and cannot change. Add a part with another name.`},
	"a part at work":       {plan(`"name": "a", "agent": "writer"`), lead(part(parts.Working, "a")), `"a" is at work. Only its "do" and "done" can change now.`},
	"the size of one":      {plan(`"name": "a", "size": "small"`), lead(part(parts.Working, "a")), `"a" is at work. Only its "do" and "done" can change now.`},
	"a part at work that is to wait": {plan(`"name": "a", "after": ["b"]`), lead(part(parts.Working, "a"), part(parts.Queued, "b")),
		`"a" is at work. Only its "do" and "done" can change now.`},
	"a halted part that is to wait": {plan(`"name": "a", "after": ["b"]`), lead(part(parts.Halted, "a"), part(parts.Queued, "b")),
		`"a" has begun. Its "after", "reads" and "review" cannot change.`},
	"a halted part that is only to read":    {plan(`"name": "a", "reads": true`), lead(part(parts.Halted, "a")), `"a" has begun. Its "after", "reads" and "review" cannot change.`},
	"a halted part with another review":     {plan(`"name": "a", "review": "consensus"`), lead(part(parts.Halted, "a")), `"a" has begun. Its "after", "reads" and "review" cannot change.`},
	"a halted part for one that only reads": {plan(`"name": "a", "agent": "critic"`), lead(part(parts.Halted, "a")), `"a" changes files, and the agent "critic" only reads.`},

	"no instruction":     {plan(`"name": "a", "reads": true`), lead(), `"a" has no "do".`},
	"a long instruction": {plan(`"name": "a", "reads": true, "do": "` + strings.Repeat("x", 16<<10+1) + `"`), lead(), `The "do" of "a" is longer than 16 KB. Name a file in place of its content.`},
	"no requirement":     {plan(`"name": "a", "do": "A", "done": [" "]`, changes("b")), lead(), `"a" changes files and has no "done". Add at least one requirement.`},
	"many requirements": {plan(`"name": "a", "do": "A", "done": ["1","2","3","4","5","6","7","8","9","10","11","12","13"]`, changes("b")), lead(),
		`"a" has more than 12 requirements, or one longer than 200 characters.`},
	"a long requirement": {plan(`"name": "a", "do": "A", "done": ["`+strings.Repeat("ä", 201)+`"]`, changes("b")), lead(),
		`"a" has more than 12 requirements, or one longer than 200 characters.`},

	"after nobody":           {plan(changes("a", "fromat"), changes("b")), lead(), `"a" comes after "fromat", and there is no such part.`},
	"after a cancelled part": {plan(changes("a", "b")), lead(part(parts.Cancelled, "b")), `"a" comes after "b", which was cancelled.`},
	"after one that it cancels": {`{"parts": [{` + changes("a", "b") + `}], "cancel": ["b"]}`, lead(part(parts.Working, "b")),
		`"a" comes after "b", which was cancelled.`},
	"one is left behind": {`{"cancel": ["b"]}`, lead(part(parts.Working, "b"), part(parts.Queued, "a", "b")), `"a" comes after "b", which was cancelled.`},
	"after itself":       {plan(changes("a", "a"), changes("b")), lead(), `"a" waits for itself.`},
	"a circle":           {plan(changes("b", "a"), changes("a", "c"), changes("c", "b"), changes("d", "a")), lead(), `"b", "a" and "c" wait for each other.`},
	"a circle with one that is there": {plan(`"name": "a", "after": ["b"]`), lead(part(parts.Queued, "a"), part(parts.Queued, "b", "a")),
		`"a" and "b" wait for each other.`},

	"cancels nobody":           {`{"cancel": ["fromat"]}`, lead(), `"cancel" has "fromat", and there is no such part.`},
	"cancels one that is done": {`{"cancel": ["a"]}`, lead(part(parts.Done, "a")), `"a" is done and cannot be cancelled.`},
	"cancels one that is done, which another comes after": {`{"parts": [{` + changes("b", "a") + `}], "cancel": ["a"]}`, lead(part(parts.Done, "a")),
		`"a" is done and cannot be cancelled.`},
	"changes and cancels one": {`{"parts": [{` + changes("a") + `}], "cancel": ["a"]}`, lead(part(parts.Queued, "a")), `"a" is in "parts" and in "cancel".`},

	"another size":   {plan(`"name": "a", "do": "A", "reads": true, "size": "large"`), lead(), `The "size" of "a" can only be "small", or "" for the model of the task.`},
	"another review": {plan(changes("a")+`, "review": "two"`, changes("b")), lead(), `The "review" of "a" can be "one", "consensus" or "debate".`},
	"a review that is not here": {plan(changes("a")+`, "review": "debate"`, changes("b")), lead(),
		`"debate" does not work on Windows.`},
	"a review of nothing": {plan(`"name": "a", "do": "A", "reads": true, "review": "one"`), lead(), `"a" changes nothing, so it has no "review".`},
	"an unknown agent":    {plan(changes("a")+`, "agent": "painter"`, changes("b")), lead(), `"a" has the agent "painter". There are: "implement", "writer", "critic".`},
	"an agent that only reads": {plan(changes("a")+`, "agent": "critic"`, changes("b")), lead(),
		`"a" changes files, and the agent "critic" only reads.`},
	"a lead that only reads": {plan(changes("a")), parts.Lead{Parts: []parts.Present{part(parts.Done, "b")}, Agents: []parts.Agent{{Name: "planner", Reads: true}}},
		`"a" changes files, and the agent "planner" only reads.`},

	"from a part":        {split, parts.Lead{IsPart: true}, `A part cannot be split. Ask the lead with a message to "lead".`},
	"no parts for these": {split, parts.Lead{Alone: true}, "This task cannot have parts."},
}

// plan is a file with these parts, each without its braces.
func plan(entries ...string) string { return `{"parts": [{` + strings.Join(entries, "}, {") + `}]}` }

// changes is a part that changes files.
func changes(name string, after ...string) string {
	return fmt.Sprintf(`"name": %q, "do": "A", "done": ["A"], "after": ["%s"]`, name, strings.Join(after, `", "`))
}

func TestTake_Refuses(t *testing.T) {
	t.Parallel()
	for name, tt := range refusals {
		plan, mistakes := parts.Take(tt.plan, tt.lead)
		if !slices.Equal(mistakes, []string{tt.want}) {
			t.Errorf("%s:\n got %q\nwant %q", name, mistakes, tt.want)
		}
		if !reflect.DeepEqual(plan, parts.Plan{}) {
			t.Errorf("%s: something of it was taken: %+v", name, plan)
		}
	}
}

// The lead hears of everything at once, in the order of its file.
func TestTake_AllMistakesAtOnce(t *testing.T) {
	t.Parallel()
	_, mistakes := parts.Take(`{"note": "", "parts": [
		{"name": "a", "size": "large", "agent": "painter", "to": 1, "by": {"c": 2}},
		{"name": "b", "do": "B", "reads": true, "after": ["c"]}
	], "cancel": ["d"]}`, lead())
	want := []string{
		`There is no field "note" in the plan. There are: "why", "parts", "cancel".`,
		`There is no field "by" in "a". There are: "name", "do", "done", "after", "reads", "size", "review", "agent".`,
		`There is no field "to" in "a". There are: "name", "do", "done", "after", "reads", "size", "review", "agent".`,
		`"a" has the agent "painter". There are: "implement", "writer", "critic".`,
		`"a" has no "do".`,
		`"a" changes files and has no "done". Add at least one requirement.`,
		`The "size" of "a" can only be "small", or "" for the model of the task.`,
		`"b" comes after "c", and there is no such part.`,
		`"cancel" has "d", and there is no such part.`,
	}
	if !slices.Equal(mistakes, want) {
		t.Errorf("\n got %q\nwant %q", mistakes, want)
	}
}

func TestFromAnswer(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		answer, rest, plan string
		found              bool
	}{
		"none":                 {" It is done.\n", " It is done.\n", "", false},
		"at the end":           {"I split it.\n\n--- plan\n{\"parts\": []}\n", "I split it.", `{"parts": []}`, true},
		"in another case":      {"I split it.\n --- Plan \n{}", "I split it.", "{}", true},
		"before a message":     {"I split it.\n--- plan\n{}\n--- message\nto: a1b2c3d4\n\nHello", "I split it.\n--- message\nto: a1b2c3d4\n\nHello", "{}", true},
		"after the evidence":   {"I split it.\n--- evidence\n{\"question\": \"?\"}\n--- plan\n{}", "I split it.\n--- evidence\n{\"question\": \"?\"}", "{}", true},
		"a mark and no more":   {"I split it.\n--- plan", "I split it.", "", true},
		"the word in the text": {"The --- plan\nis short.", "The --- plan\nis short.", "", false},
	} {
		rest, plan, found := parts.FromAnswer(tt.answer)
		if rest != tt.rest || plan != tt.plan || found != tt.found {
			t.Errorf("%s: got %q, %q, %v", name, rest, plan, found)
		}
	}
}

// FuzzTake checks that no file breaks the reading, and that only a whole plan is taken.
func FuzzTake(f *testing.F) {
	f.Add(split)
	for _, tt := range refusals {
		f.Add(tt.plan)
	}
	f.Fuzz(func(t *testing.T, content string) {
		for _, lead := range []parts.Lead{{}, lead(), lead(part(parts.Done, "a"), part(parts.Queued, "b", "a"), part(parts.Working, "c"))} {
			plan, mistakes := parts.Take(content, lead)
			if (len(plan.Parts)+len(plan.Cancel) == 0) == (len(mistakes) == 0) {
				t.Errorf("took %+v and said %q", plan, mistakes)
			}
		}
	})
}
