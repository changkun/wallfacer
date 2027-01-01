// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"latere.ai/x/pkg/relpath"

	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/material"
	"latere.ai/x/wallfacer/internal/pkg/folderlist"
	"latere.ai/x/wallfacer/internal/pkg/gitfolder"
	"latere.ai/x/wallfacer/internal/pkg/marked"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
	"latere.ai/x/wallfacer/internal/prompts"
	"latere.ai/x/wallfacer/internal/store"
)

const (
	// evidenceMark stands before the evidence at the end of an answer. An agent that cannot
	// write into the folder of its task hands it in like this.
	evidenceMark = "--- evidence"
	// evidenceInCopy is where such an agent puts pictures, in its working copy.
	evidenceInCopy = ".wallfacer-evidence"
	// mostEvidenceFile is how many bytes of the file of an agent are read.
	mostEvidenceFile = 1 << 20
)

// shows is what the agents of a run show for the requirements of the task.
type shows struct {
	given   []string
	entries []evidence.Entry  // as they are stored
	begin   trees             // the files at the beginning of the run
	files   trees             // as they were at the end of the last turn that could change them
	heads   map[string]string // the last commit of each working copy then
	changed bool              // the agents of this run have changed files
	maker   *worker           // who has come to an answer last, of those that change files
	said    string            // this answer
	missing []string          // what this agent has not handed in
	pauses  string            // what it has asked the person instead
	asked   bool              // it was asked for what is missing
}

// openEvidence prepares the folder in which the agents show what they have checked. What was
// shown before is there again, also when the folder has gone with the working copies.
func (x *taskRun) openEvidence(ctx context.Context) {
	s := &x.shows
	s.begin = readTrees(ctx, x.worktrees)
	s.files, s.heads, s.given = s.begin, readHeads(ctx, x.worktrees), x.task.Given()
	before, err := x.store.Evidence(x.id)
	x.check("the evidence of a task", err)
	s.entries = evidence.Carry(before, s.given)
	if x.task.Unchanged { // until this run has ended, nobody knows
		x.filesUnchanged(false)
	}
	if x.task.Question != "" { // it has its answer, or is asked something else
		x.asks("")
	}
	if err := x.layOutEvidence(before); err != nil {
		logger.Runner.Warn("an agent does not find its earlier evidence", "task", x.id, "error", err)
	}
	x.markOld() // the server can have ended before it was marked
	for _, dir := range x.worktrees {
		if err := x.r.ignoreEvidenceIn(ctx, dir); err != nil {
			logger.Runner.Warn("pictures of an agent can get into its commits", "task", x.id, "worktree", dir, "error", err)
		}
	}
}

// layOutEvidence writes the file of the agents as it is stored, when there is none or when the
// numbers in it are those of other requirements by now.
func (x *taskRun) layOutEvidence(before []evidence.Entry) error {
	folder := x.r.folderOf(x.id).evidence()
	file := filepath.Join(folder, evidence.FileName)
	if len(before) == 0 || onDisk(file) && slices.Equal(before, x.shows.entries) {
		return nil
	}
	pictures := string(x.store.EvidencePictures(x.id))
	for _, e := range x.shows.entries {
		if e.File == "" || onDisk(filepath.Join(folder, e.File)) {
			continue
		}
		content, err := os.ReadFile(filepath.Join(pictures, e.File))
		if err != nil {
			return err
		}
		if err := wholefile.Write(filepath.Join(folder, e.File), content, 0o644); err != nil {
			return err
		}
	}
	content, err := evidence.Write(x.shows.entries)
	if err != nil {
		return err
	}
	return wholefile.Write(file, content, 0o644)
}

// ignoreEvidenceIn keeps the pictures in a working copy out of the commits that an agent makes.
// The rule stands in the repository of the copy and not in a file of the work.
func (r *Runner) ignoreEvidenceIn(ctx context.Context, dir string) error {
	repo, err := gitfolder.Of(ctx, dir)
	if err != nil {
		return err
	}
	file := filepath.Join(repo.Common, "info", "exclude")
	if isOurs, err := relpath.Contains(r.worktreesDir, file); err != nil || !isOurs {
		return err // a worktree of the person's repository, whose rules are theirs
	}
	const rule = "/" + evidenceInCopy + "/"
	content, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) || slices.Contains(strings.Split(string(content), "\n"), rule) {
		return err
	}
	// It keeps its time, by which a copy finds out that the person has changed theirs since.
	was, statErr := os.Stat(file)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	if len(content) > 0 && content[len(content)-1] != '\n' {
		content = append(content, '\n')
	}
	if err := os.WriteFile(file, append(content, rule+"\n"...), 0o644); err != nil || statErr != nil {
		return err
	}
	return os.Chtimes(file, was.ModTime(), was.ModTime())
}

// evidenceFile returns the file that the agents of the task write.
func (x *taskRun) evidenceFile() string {
	return filepath.Join(x.r.folderOf(x.id).evidence(), evidence.FileName)
}

// sayEvidence returns what an agent that changes files is told about the evidence that it hands
// in. One that only finds something out for its lead shows what this has asked for, if anything.
func (x *taskRun) sayEvidence(w *worker) string {
	if !w.changesFiles() || x.onlyReads() && len(x.shows.given) == 0 {
		return ""
	}
	return prompts.Default.Evidence(prompts.EvidenceData{
		File: x.evidenceFile(), Mark: evidenceMark, InCopy: evidenceInCopy,
		Most: evidence.Most, MostPicture: evidence.MostPicture >> 20,
		Programs: x.sayPrograms(), Given: sayGiven(x.r.folderOf(x.id).evidence(), x.shows.given),
	})
}

// onlyReads reports whether the task is a part whose answer is its result.
func (x *taskRun) onlyReads() bool { return x.task.IsPart() && x.task.Part.Reads }

// sayGiven numbers the requirements that a task was given. Long ones are in a file, which the
// agent reads.
func sayGiven(folder string, given []string) string {
	lines := make([]string, len(given))
	for i, says := range given {
		lines[i] = fmt.Sprintf("%d. %s", i+1, says)
	}
	list := strings.Join(lines, "\n")
	if utf8.RuneCountInString(list) <= material.Limit {
		return list
	}
	file := filepath.Join(folder, "requirements.md")
	if err := wholefile.Write(file, []byte(list+"\n"), 0o644); err != nil {
		logger.Runner.Warn("long requirements stand in a prompt", "file", file, "error", err)
		return list
	}
	return fmt.Sprintf("There are %d, and they stand in %s. Read them all.", len(given), file)
}

// sayPrograms returns the commands that start the app of the workspace in the working copies.
func (x *taskRun) sayPrograms() (said []string) {
	for _, p := range x.r.choicesOf(x.r.homeOf(x.id)).Programs {
		dir := x.worktrees[p.Folder]
		if dir == "" {
			continue
		}
		said = append(said, fmt.Sprintf("%s, in %s: `%s`", p.Name, filepath.Join(dir, filepath.FromSlash(p.Within)), p.Start))
	}
	return said
}

// takeEvidence stores what an agent shows at the end of its turn, and takes it out of the answer.
// Of one that was stopped nothing is missing. The caller holds x.mu.
func (x *taskRun) takeEvidence(ctx context.Context, w *worker, out *agentOutput, ended bool) {
	s, folder := &x.shows, x.r.folderOf(x.id).evidence()
	x.r.movePictures(x.id, x.worktrees)
	files := readTrees(ctx, x.worktrees)
	changed := x.haveChanged(ctx, files)
	s.files, s.heads, s.changed = files, readHeads(ctx, x.worktrees), s.changed || changed
	if ended {
		out.Answer = x.partEvidence(out.Answer)
		s.maker, s.said = w, out.Answer
	}
	now, err := readHanded(folder, s.given)
	switch {
	case err != nil:
		now = evidence.Handed{Entries: slices.Clone(s.entries), Missing: []string{whatIsWrong(err)}}
	case now.Question != "":
		now = x.pause(now)
	}
	evidence.Follow(s.entries, now.Entries, changed && !x.checkedLast(ctx))
	s.missing = slices.Concat(now.Missing, evidence.ToRepeat(now.Entries))
	if now.Question != s.pauses {
		s.pauses = now.Question
		x.asks(s.pauses)
	}
	if len(now.Entries) == 0 || !changed && slices.Equal(now.Entries, s.entries) {
		return
	}
	s.entries = now.Entries
	x.keepEvidence(now)
	x.markOld()
}

// wantChecked hands work to its person that only automation has accepted, when not all of it is
// checked: its agent has changed it since, to solve a conflict or to have a hook pass.
func (l *landing) wantChecked(task *store.Task) error {
	if !task.Landing.ByAutomation || !task.Evidence.LacksSomething() {
		return nil
	}
	return forPerson(store.ProblemChanged, nil, "The agent has changed files since the work was accepted automatically, and has not checked all of it again. "+
		"Have it check the rest, or %s.", l.mergeAgain())
}

// keepEvidence stores what was handed in, also when the run was stopped meanwhile.
func (x *taskRun) keepEvidence(now evidence.Handed) {
	x.check("the evidence of a task", x.store.KeepEvidence(x.ctx, x.id, now.Entries, now.Pictures))
}

// partEvidence takes the evidence out of an answer and puts it where an agent writes it that can.
func (x *taskRun) partEvidence(answer string) (rest string) {
	rest, handed, _ := marked.Take(answer, evidenceMark)
	if handed == "" {
		return answer
	}
	if err := wholefile.Write(x.evidenceFile(), []byte(handed), 0o644); err != nil {
		logger.Runner.Warn("the evidence stays in the answer of an agent", "task", x.id, "error", err)
		return answer
	}
	return rest
}

// movePictures takes the pictures of an agent out of the working copies, before anybody commits
// or lands what is there.
func (r *Runner) movePictures(task uuid.UUID, copies map[string]string) {
	for _, dir := range slices.Sorted(maps.Values(copies)) {
		if err := movePictures(filepath.Join(dir, evidenceInCopy), r.folderOf(task).evidence()); err != nil {
			logger.Runner.Warn("take the pictures of an agent out of its working copy", "task", task, "worktree", dir, "error", err)
		}
	}
}

func movePictures(from, to string) error {
	info, err := os.Lstat(from)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		entries, err := folderlist.Read(from)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			if err := wholefile.Rename(filepath.Join(from, e.Name()), filepath.Join(to, e.Name())); err != nil {
				return err
			}
		}
	}
	return os.RemoveAll(from)
}

// readHanded reads what an agent has handed in.
func readHanded(folder string, given []string) (evidence.Handed, error) {
	content, err := readFileIn(folder, evidence.FileName, mostEvidenceFile)
	if err != nil {
		return evidence.Handed{}, err
	}
	return evidence.Read(content, given, func(name string) ([]byte, error) {
		return readFileIn(folder, filepath.Base(filepath.FromSlash(name)), evidence.MostPicture+1)
	})
}

// readFileIn returns at most the first bytes of a file in a folder that an agent writes to.
func readFileIn(folder, name string, most int64) ([]byte, error) {
	root, err := os.OpenRoot(folder) // no link leads out of it
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }() // it was only read
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() { // to open a pipe would wait for its other end
		return nil, fmt.Errorf("%s is no file", name)
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // it was only read
	return io.ReadAll(io.LimitReader(f, most))
}

// whatIsWrong says why nothing could be read, in words for the agent.
func whatIsWrong(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "The file is missing."
	}
	return "The file cannot be read: " + err.Error()
}

// pause is for an agent that has handed in a question: the work is not finished, so nothing is
// missing yet, and what was shown before still stands. The question goes from the folder, so that
// it does not count for the next turn too.
func (x *taskRun) pause(handed evidence.Handed) evidence.Handed {
	if err := os.Remove(x.evidenceFile()); err != nil {
		logger.Runner.Warn("a question of an agent stays in the place of its evidence", "task", x.id, "error", err)
	}
	return evidence.Handed{Question: handed.Question, Entries: slices.Clone(x.shows.entries)}
}

// askForEvidence has the agent that worked last show once what it has not shown, when the run has
// changed files and its work is finished. err is how the workflow has ended, and stays what it is
// unless the run is over with the turn: the work is done, whatever comes of this.
func (x *taskRun) askForEvidence(ctx context.Context, err error) error {
	s := &x.shows
	if err != nil || s.maker == nil || s.pauses != "" || len(s.missing) == 0 || !x.hasToShow() || x.isNeeded() {
		return err
	}
	s.asked = true
	x.aside, x.before = true, new(s.files)
	x.mail.handsTo(nil)
	x.note("The agent was asked to show what it has checked.")
	why := "Files have changed, and this"
	if x.onlyReads() {
		why = "This"
	}
	ask := fmt.Sprintf("%s is missing in %s:\n\n- %s\n\nCheck it now and bring the file up to date. "+
		"Leave \"old\" out of an entry that you have checked again. Where you cannot check something, write why. Change nothing else, unless you find a fault.",
		why, x.evidenceFile(), strings.Join(s.missing, "\n- "))
	last := ""
	if s.said != "" {
		last = "You have done this work already. Your last turn ended with:\n\n" + s.said
	}
	_, err = x.untilAnswered(ctx, s.maker, "", ask, paragraphs(s.maker.fresh, last, ask))
	if ctx.Err() != nil || x.r.isCancelled(x.id) {
		return err
	}
	if err != nil && x.broken == nil {
		logger.Runner.Warn("an agent has not shown what is missing", "task", x.id, "error", err)
	}
	return nil
}

// hasToShow reports whether the agents of this run have done something that has to be checked.
func (x *taskRun) hasToShow() bool {
	s := &x.shows
	if x.onlyReads() {
		return len(s.given) > 0
	}
	return s.changed && s.files.differ(s.begin) || x.hasMergedParts()
}

// hasMergedParts reports whether the work is made of that of others too, which its agent has to
// have seen together. A run that only answers something has nothing to do with that.
func (x *taskRun) hasMergedParts() bool {
	return !x.aside && slices.ContainsFunc(x.store.PartsOf(x.ctx, x.id), func(t store.Task) bool {
		return t.Status == store.TaskStatusDone && len(t.CommitHashes)+len(t.SnapshotDiffs) > 0
	})
}

// sayUnchanged has the task say at the end of a run when nothing of its work has to be shown,
// because there is not a single changed file. Files that cannot be compared can have changed.
func (x *taskRun) sayUnchanged(ctx context.Context) {
	if x.r.isCancelled(x.id) { // the files are gone, or about to go
		return
	}
	if task, err := x.read(); err != nil {
		x.check("whether files have changed", err)
	} else if hasNoChange(ctx, task) {
		x.filesUnchanged(true)
	}
}

// hasNoChange reports whether a task is known to have not a single changed file.
func hasNoChange(ctx context.Context, task *store.Task) bool {
	for folder := range task.WorktreePaths {
		files, err := changedIn(ctx, task, folder)
		if err != nil {
			logger.Runner.Warn("a task does not know whether it has changed files", "task", task.ID, "folder", folder, "error", err)
			return false
		}
		if len(files) > 0 {
			return false
		}
	}
	return true
}

// isNeeded reports whether the task goes on after this run, so that its work is not finished: it
// waits for another task, or its person has written to it.
func (x *taskRun) isNeeded() bool {
	task, err := x.read()
	if err != nil {
		x.check("whether the task goes on", err)
		return true
	}
	return task.WaitsForAnswer() || slices.ContainsFunc(task.WaitingMessages(), func(m store.Message) bool { return m.From.Kind == store.FromPerson })
}

// evidenceIsOld marks everything that was shown as old, after a turn that has ended with the
// server: nobody knows what it has changed.
func (t taskRecord) evidenceIsOld() {
	entries, err := t.store.Evidence(t.id)
	if err != nil || len(entries) == 0 {
		t.check("the evidence of a task", err)
		return
	}
	now := slices.Clone(entries)
	evidence.Follow(entries, now, true)
	t.check("the evidence of a task", t.store.KeepEvidence(t.ctx, t.id, now, nil))
}
