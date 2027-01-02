// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner_test

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"latere.ai/x/wallfacer/internal/executor"
	"latere.ai/x/wallfacer/internal/harness"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/place/computer"
	"latere.ai/x/wallfacer/internal/runner"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/store/storetest"
	"latere.ai/x/wallfacer/internal/testenv/testwait"
	"latere.ai/x/wallfacer/internal/workcopy"
)

// The tests of this package see the runner from outside: they build it with
// NewRunner, call its exported methods, and check the stored task, its events,
// the files and the git history. Every agent is this test binary, started
// again as a fake that answers from a script.

// agentDirVar names the folder that holds the script of the fake agents and
// receives a record of each launch. It turns the test binary into an agent.
const agentDirVar = "WALLFACER_OUTSIDE_AGENT_DIR"

// reply is what one launch of the fake agent does, in the order of the fields.
type reply struct {
	Talk   int               // lines to print first, one each 50 ms
	Hold   bool              // wait until the test calls release
	Files  map[string]string // files to write in the working folder, or at a path with a variable
	Git    [][]string        // git commands to run there
	Late   map[string]string // files that it writes after those, when it has handed in its evidence
	Mute   bool              // hand in no evidence for that by itself
	Stdout string
	Stderr string
	Last   string // codex's last message, which codex writes to a file
	Exit   int
}

// rule holds the replies for the launches whose command line or input contains Match.
// They are used in order, each once. The first rule that matches counts.
type rule struct {
	Match   string
	Replies []reply
}

// launch is the record of one launch.
type launch struct {
	Harness string
	Dir     string
	Empty   bool // the folder had no file
	// Material is what lay in a folder that was made for the agent to read, by the name of the file.
	Material map[string]string
	Args     []string
	Input    string
}

func init() {
	if dir := os.Getenv(agentDirVar); dir != "" && os.Getenv("WALLFACER_AGENT") != "" {
		os.Exit(runFakeAgent(dir))
	}
}

// runFakeAgent plays one launch and returns its exit code.
func runFakeAgent(dir string) int {
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "fake agent:", err)
		return 97
	}
	data, err := os.ReadFile(filepath.Join(dir, "script.json"))
	if err != nil {
		return fail(err)
	}
	var rules []rule
	if err := json.Unmarshal(data, &rules, jsonopt.Read); err != nil {
		return fail(err)
	}
	cwd, _ := os.Getwd()
	files, _ := os.ReadDir(".")
	input, _ := io.ReadAll(os.Stdin)
	record, err := json.Marshal(launch{
		Harness: os.Getenv("WALLFACER_AGENT"), Dir: cwd, Empty: len(files) == 0, Material: materialIn(cwd), Args: os.Args[1:], Input: string(input),
	}, jsonopt.Write)
	if err != nil {
		return fail(err)
	}
	line := strings.Join(append(os.Args[1:], string(input)), " ")
	i := slices.IndexFunc(rules, func(r rule) bool { return strings.Contains(line, r.Match) })
	n := 0
	if i >= 0 {
		n = claim(dir, fmt.Sprintf("rule-%d", i))
	}
	// A test may be waiting for the record, so it appears as a whole. The test can stop this
	// agent from then on, and the next one must not get the same reply.
	name := filepath.Join(dir, fmt.Sprintf("launch-%03d", claim(dir, "launch")))
	if err := errors.Join(os.WriteFile(name, record, 0o600), os.Rename(name, name+".json")); err != nil {
		return fail(err)
	}
	if i < 0 {
		return fail(fmt.Errorf("no rule for %q", line))
	}
	if n >= len(rules[i].Replies) {
		return fail(fmt.Errorf("no reply left for %q", rules[i].Match))
	}
	rep := rules[i].Replies[n]

	for range rep.Talk {
		fmt.Print(started)
		time.Sleep(50 * time.Millisecond)
	}
	fmt.Print(rep.Stdout)
	for deadline := time.Now().Add(time.Minute); rep.Hold && time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
			break
		}
	}
	if folder := os.Getenv("WALLFACER_TASK_DIR"); folder != "" && len(rep.Files)+len(rep.Git) > 0 && !rep.Mute {
		again := strings.Replace(someEvidence, "exit code 0", time.Now().String(), 1) // it has tested what it has changed
		if err := os.WriteFile(filepath.Join(folder, "evidence", "evidence.json"), []byte(again), 0o600); err != nil {
			return fail(err)
		}
	}
	now := time.Now()
	for i, files := range []map[string]string{rep.Files, rep.Late} {
		for _, name := range slices.SortedFunc(maps.Keys(files), evidenceLast) {
			to, at := os.ExpandEnv(name), now.Add(time.Duration(i)*time.Second) // later for a clock that ticks slowly too
			if err := errors.Join(os.MkdirAll(filepath.Dir(to), 0o755), os.WriteFile(to, []byte(files[name]), 0o600), os.Chtimes(to, at, at)); err != nil {
				return fail(err)
			}
		}
	}
	for _, args := range rep.Git {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			return fail(fmt.Errorf("git %v: %w\n%s", args, err, out))
		}
	}
	if k := slices.Index(os.Args, "--output-last-message"); k > 0 && rep.Last != "" {
		if err := os.WriteFile(os.Args[k+1], []byte(rep.Last), 0o600); err != nil {
			return fail(err)
		}
	}
	fmt.Fprint(os.Stderr, rep.Stderr)
	return rep.Exit
}

// someEvidence is what an agent hands in for its work in a test that is about something else.
const someEvidence = `{"requirements": [{"says": "It works", "by": "output", "run": "true", "after": "exit code 0"}]}`

// evidenceLast is the order in which an agent writes files: it shows what it has checked when the
// work is done.
func evidenceLast(a, b string) int {
	last := func(name string) int { return strings.Count(name, handedIn) }
	return cmp.Or(cmp.Compare(last(a), last(b)), cmp.Compare(a, b))
}

// materialIn returns the files of a folder that was made for one agent, and nothing for any
// other folder.
func materialIn(dir string) map[string]string {
	if !strings.HasPrefix(filepath.Base(dir), "wallfacer-material-") {
		return nil
	}
	files, _ := os.ReadDir(dir)
	all := map[string]string{}
	for _, f := range files {
		content, _ := os.ReadFile(filepath.Join(dir, f.Name()))
		all[f.Name()] = string(content)
	}
	return all
}

// claim returns how many times name was claimed before. Making a folder either
// succeeds or finds it taken, so two agents never get the same number.
func claim(dir, name string) int {
	for n := 0; ; n++ {
		err := os.Mkdir(filepath.Join(dir, fmt.Sprintf("%s.%d", name, n)), 0o755)
		if err == nil {
			return n
		}
		if !os.IsExist(err) {
			panic(err)
		}
	}
}

// says is a run of claude that ends with text.
func says(text string) reply { return ends(text, "end_turn", false) }

// ends is a run of claude in session s1 that ends for the given reason. It
// used 7 input and 3 output tokens for half a dollar.
func ends(text, reason string, isError bool) reply {
	return reply{Stdout: fmt.Sprintf(`{"type":"result","result":%q,"session_id":"s1","stop_reason":%q,"is_error":%v,"total_cost_usd":0.5,`+
		`"usage":{"input_tokens":7,"output_tokens":3}}`+"\n", text, reason, isError)}
}

// started is what claude prints first.
const started = `{"type":"system","subtype":"init","session_id":"s1"}` + "\n"

// codexSays is a run of codex that ends with text.
func codexSays(text string) reply {
	return reply{Stdout: `{"type":"turn.completed","session_id":"c1"}` + "\n", Last: text}
}

// always is a rule that answers any launch.
func always(replies ...reply) []rule { return []rule{{Match: "", Replies: replies}} }

// Phrases by which a rule tells the prompts of the roles apart.
const (
	oversightPrompt = "Summarize what a coding agent did"
	commitPrompt    = "Write a git commit message"
	conflictPrompt  = "needs to be rebased onto"
	titlePrompt     = "word title that captures"
)

// oversightReply is a summary the runner accepts.
var oversightReply = says(`{"phases":[{"title":"Did the work","summary":"All of it"}]}`)

// bench is a runner with its store and its fake agents.
type bench struct {
	*runner.Runner
	t     *testing.T
	store *store.Store
	cfg   runner.RunnerConfig
	dir   string // the folder of the fake agents
	data  string // the folder of the store

	mu     sync.Mutex
	booked []store.TurnUsageRecord // what agents have used without a task
}

// newBench builds a runner on the given workspaces whose agents follow rules.
// configure may change the configuration first.
func newBench(t *testing.T, workspaces []string, rules []rule, configure ...func(*runner.RunnerConfig)) *bench {
	t.Helper()
	b := &bench{t: t, dir: t.TempDir()}
	b.follow(rules)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	b.cfg = runner.RunnerConfig{
		Workspaces: workspaces, WorktreesDir: filepath.Join(root, "worktrees"), TmpDir: filepath.Join(root, "tmp"),
		AgentsDir: filepath.Join(root, "agents"), FlowsDir: filepath.Join(root, "flows"),
		Binaries: harness.Binaries{harness.Claude: self, harness.Codex: self},
	}
	b.cfg.EnvFile = filepath.Join(root, ".env")
	// The agents get the lines of the env file as variables.
	writeFile(t, b.cfg.EnvFile, agentDirVar+"="+b.dir+"\nOPENAI_API_KEY=key\n")
	for _, c := range configure {
		c(&b.cfg)
	}
	b.cfg.Code = computer.With(executor.NewHostBackend(executor.HostBackendConfig{
		Binaries: b.cfg.Binaries, EnvFile: b.cfg.EnvFile, AgentNice: -1, MaxAgents: b.cfg.MaxAgents,
		Sessions: filepath.Join(root, "sessions"), Temporary: b.cfg.TmpDir,
	}))
	for _, dir := range []string{b.cfg.WorktreesDir, b.cfg.TmpDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b.data = filepath.Join(root, "data")
	if b.store, err = storetest.NewFileStore(t, b.data); err != nil {
		t.Fatal(err)
	}
	b.Runner = runner.NewRunner(b.store, b.cfg)
	t.Cleanup(func() {
		b.release()
		b.Shutdown()
		b.store.WaitCompaction()
	})
	return b
}

// follow has the agents that start from now on follow rules, for one that needs to
// know the tasks.
func (b *bench) follow(rules []rule) {
	b.t.Helper()
	script, err := json.Marshal(rules, jsonopt.Write)
	if err != nil {
		b.t.Fatal(err)
	}
	// None of the new replies has been given.
	given, err := filepath.Glob(filepath.Join(b.dir, "rule-*"))
	if err != nil {
		b.t.Fatal(err)
	}
	for _, name := range given {
		if err := os.Remove(name); err != nil {
			b.t.Fatal(err)
		}
	}
	writeFile(b.t, filepath.Join(b.dir, "script.json"), string(script))
}

// withEnv adds lines to the env file of the runner.
func withEnv(t *testing.T, lines ...string) func(*runner.RunnerConfig) {
	t.Helper()
	return func(c *runner.RunnerConfig) {
		writeFile(t, c.EnvFile, readFile(c.EnvFile)+strings.Join(lines, "\n")+"\n")
	}
}

// release lets the agents that hold go on.
func (b *bench) release() {
	b.t.Helper()
	writeFile(b.t, filepath.Join(b.dir, "release"), "")
}

// holdAgain has the agents that start from now on wait for the next release.
func (b *bench) holdAgain() {
	b.t.Helper()
	if err := os.Remove(filepath.Join(b.dir, "release")); err != nil {
		b.t.Fatal(err)
	}
}

// launches returns the launches so far, in order.
func (b *bench) launches() []launch {
	b.t.Helper()
	paths, err := filepath.Glob(filepath.Join(b.dir, "launch-*.json"))
	if err != nil {
		b.t.Fatal(err)
	}
	slices.Sort(paths)
	var out []launch
	for _, p := range paths {
		// Windows shows the new name before it lets go of the file.
		var data []byte
		runner.WaitUntil(b.t, "the record "+p+" can be read", func() bool {
			var err error
			data, err = os.ReadFile(p)
			return err == nil
		})
		var l launch
		if err := json.Unmarshal(data, &l, jsonopt.Read); err != nil {
			b.t.Fatal(err)
		}
		out = append(out, l)
	}
	return out
}

// harnesses names the harness of each launch.
func (b *bench) harnesses() string {
	b.t.Helper()
	var ids []string
	for _, l := range b.launches() {
		ids = append(ids, l.Harness)
	}
	return strings.Join(ids, " ")
}

// addTask creates a task and moves it to status.
func (b *bench) addTask(status store.TaskStatus, opts store.TaskCreateOptions) *store.Task {
	b.t.Helper()
	if opts.Prompt == "" {
		opts.Prompt = "do the work"
	}
	task, err := b.store.CreateTaskWithOptions(context.Background(), opts)
	if err != nil {
		b.t.Fatal(err)
	}
	if status != store.TaskStatusBacklog {
		if err := b.store.ForceUpdateTaskStatus(context.Background(), task.ID, status); err != nil {
			b.t.Fatal(err)
		}
	}
	return b.task(task)
}

// addWorktreeTask creates a task in status whose worktrees are set up, and
// returns it with the worktree of the first workspace.
func (b *bench) addWorktreeTask(status store.TaskStatus) (*store.Task, string) {
	b.t.Helper()
	return b.withWorktrees(b.addTask(store.TaskStatusBacklog, store.TaskCreateOptions{}), status)
}

// withWorktrees gives a task from the backlog its working copies and a status.
func (b *bench) withWorktrees(task *store.Task, status store.TaskStatus) (*store.Task, string) {
	b.t.Helper()
	paths, branch, err := b.EnsureTaskWorktrees(task.ID, nil, "")
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.store.UpdateTaskWorktrees(context.Background(), task.ID, paths, branch); err != nil {
		b.t.Fatal(err)
	}
	if err := b.store.ForceUpdateTaskStatus(context.Background(), task.ID, status); err != nil {
		b.t.Fatal(err)
	}
	return b.task(task), paths[b.cfg.Workspaces[0]]
}

// task reads the stored state of a task.
func (b *bench) task(task *store.Task) *store.Task {
	b.t.Helper()
	got, err := b.store.GetTask(context.Background(), task.ID)
	if err != nil {
		b.t.Fatal(err)
	}
	return got
}

// run has the agent of a task in progress work, and waits for it and its
// follow-up work.
func (b *bench) run(task *store.Task) *store.Task {
	b.t.Helper()
	b.RunBackground(task.ID)
	b.settle()
	return b.task(task)
}

// say writes to the task as its person, and starts its agent when that has the
// task go on.
func (b *bench) say(task *store.Task, text string) {
	b.t.Helper()
	posted, err := b.store.Post(context.Background(), task.ID, store.Message{From: store.Sender{Kind: store.FromPerson}, Text: text})
	if err != nil {
		b.t.Fatal(err)
	}
	if posted.Starts {
		b.RunBackground(task.ID)
	}
}

// tell is say, and waits for what follows from it.
func (b *bench) tell(task *store.Task, text string) *store.Task {
	b.t.Helper()
	b.say(task, text)
	b.settle()
	return b.task(task)
}

// accept accepts the work of a task that waits. It lands in the background.
func (b *bench) accept(task *store.Task) {
	b.t.Helper()
	b.enter(task, store.Acceptance{By: store.TriggerUser})
}

// enter is accept for somebody else, or with what a person has looked at.
func (b *bench) enter(task *store.Task, a store.Acceptance) {
	b.t.Helper()
	testwait.Tick(b.t) // a person is slower than the clock, whose times are the order of the line
	if err := b.store.Accept(b.t.Context(), task.ID, a); err != nil {
		b.t.Fatal(err)
	}
	b.Land(task.ID)
}

// land is accept, and waits until the task is done or its person has to decide.
func (b *bench) land(task *store.Task) *store.Task {
	b.t.Helper()
	b.accept(task)
	b.settle()
	return b.task(task)
}

// settle waits for all background work. Shutdown would do so once only: a runner
// starts nothing in the background after it.
func (b *bench) settle() {
	b.t.Helper()
	runner.WaitUntil(b.t, "the background work is done", func() bool { return len(b.PendingGoroutines()) == 0 })
}

// events returns the payloads of a task's events of one type, one per line.
func (b *bench) events(task *store.Task, typ store.EventType) string {
	b.t.Helper()
	events, err := b.store.GetEvents(context.Background(), task.ID)
	if err != nil {
		b.t.Fatal(err)
	}
	var sb strings.Builder
	for _, e := range events {
		if e.EventType == typ {
			sb.Write(e.Data)
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// running lists the agents that work.
func (b *bench) running() []place.Running {
	b.t.Helper()
	running, err := b.cfg.Code.Running(b.t.Context())
	if err != nil {
		b.t.Fatal(err)
	}
	return running
}

// text returns what p points to, or a note that it is unset.
func text(p *string) string {
	if p == nil {
		return "<unset>"
	}
	return *p
}

// writeFile creates path with its parents.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// readFile returns the content of path, or a note that there is none.
func readFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return "<no file>"
	}
	return string(data)
}

// remove deletes path and what is below it.
func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

// lose removes a working copy with its repository.
func lose(t *testing.T, copied string) {
	t.Helper()
	if err := workcopy.Remove(copied); err != nil {
		t.Fatal(err)
	}
}

// move renames a file or a folder.
func move(t *testing.T, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
}

// realPath resolves the links in the longest part of path that exists.
func realPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if os.IsNotExist(err) {
		return filepath.Join(realPath(t, filepath.Dir(path)), filepath.Base(path))
	}
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// exists reports whether something is at path.
func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// git runs one git command and returns its trimmed output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// commit commits one file on the branch checked out in dir.
func commit(t *testing.T, dir, name, content string) {
	t.Helper()
	writeFile(t, filepath.Join(dir, name), content)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-m", "change "+name)
}
