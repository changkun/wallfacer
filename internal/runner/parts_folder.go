// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package runner

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/evidence"
	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/parts"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/place"
	"latere.ai/x/wallfacer/internal/store"
)

// The folder for parts is in that of a task whose work is split. The agent of the task, the lead,
// writes the plan there and finds what the parts have come to. The agents of the parts read it.
//
//	plan.json            how the lead wants its work split, until the server takes it
//	task.md              the whole task
//	state.json           the parts, how far they are and where the files of each are
//	<name>/answer.md     what the agent of a part has ended its last turn with
//	<name>/evidence.json what it has shown
//	<name>/against.md    what keeps its work from being merged
const (
	partsFolder   = "parts"
	planFile      = partsFolder + "/" + parts.FileName
	wholeTaskFile = partsFolder + "/task.md"
	stateFile     = partsFolder + "/state.json"
	answerPart    = "answer.md"
	againstPart   = "against.md"
)

// partFile names a file about a part.
func partFile(part, file string) string { return path.Join(partsFolder, part, file) }

// partState is what the agents read about a part.
type partState struct {
	Name     string    `json:"name"`
	State    string    `json:"state"`
	After    []string  `json:"after,omitempty"`
	Reads    bool      `json:"reads,omitzero"`
	Minutes  int       `json:"minutes,omitzero"`
	CostUSD  float64   `json:"cost_usd,omitzero"`
	Answer   string    `json:"answer,omitempty"` // the paths of files, as in what follows
	Evidence string    `json:"evidence,omitempty"`
	Against  string    `json:"against,omitempty"`
	Copies   []string  `json:"copies,omitempty"`  // of the files, as long as they are not merged
	Commits  []string  `json:"commits,omitempty"` // the last one in each folder, once they are
	Since    time.Time `json:"since"`
}

// layOutParts writes into the folder of a task what its agent and those of its parts read about
// the parts. An agent can do its work without it.
func (r *Runner) layOutParts(lead taskRecord) {
	if err := r.writeParts(lead); err != nil {
		logger.Runner.Warn("agents do not find what the parts of a task have come to", "task", lead.id, "error", err)
	}
}

func (r *Runner) writeParts(lead taskRecord) error {
	task, err := lead.read()
	if err != nil {
		return err
	}
	all := lead.store.PartsOf(lead.ctx, lead.id)
	if len(all) == 0 {
		return nil
	}
	folder := r.folderOf(lead.id)
	whole := paragraphs(lead.store.FilesOf(lead.id).Tell(task.Prompt, task.Files), task.Criteria)
	files := []place.TaskFile{{Name: wholeTaskFile, Content: []byte(whole + "\n")}}
	states, folders := make([]partState, len(all)), make([]string, len(all))
	for i := range all {
		of, err := tellOfPart(lead, folder, &all[i], partNames(all), &states[i])
		if err != nil {
			return fmt.Errorf("the part %q: %w", all[i].Part.Name, err)
		}
		files = append(files, of...)
		folders[i] = path.Join(partsFolder, all[i].Part.Name)
	}
	content, err := json.Marshal(map[string][]partState{"parts": states}, jsonopt.Write, jsontext.WithIndent("  "))
	if err != nil {
		return err
	}
	if err := folder.Make(folders...); err != nil { // one for each part, also before it has come to something
		return err
	}
	if err := folder.Write(append(files, place.TaskFile{Name: stateFile, Content: content})...); err != nil {
		return err
	}
	for _, is := range states {
		if is.Against == "" {
			if err := folder.Remove(partFile(is.Name, againstPart)); err != nil {
				return err
			}
		}
	}
	return nil
}

// tellOfPart fills in what is said of a part, and returns the files with what it has come to.
func tellOfPart(lead taskRecord, folder taskFolder, part *store.Task, names map[string]string, is *partState) (files []place.TaskFile, err error) {
	*is = partState{
		Name: part.Part.Name, State: sayState(lead.store, part), Reads: part.Part.Reads, Since: part.UpdatedAt,
		Minutes: int(time.Duration(part.WorkedMS) * time.Millisecond / time.Minute), CostUSD: part.Usage.CostUSD,
	}
	file := func(name string, content []byte) (at string) {
		name = partFile(is.Name, name)
		files = append(files, place.TaskFile{Name: name, Content: content})
		return folder.Path(name)
	}
	for _, id := range part.DependsOn {
		is.After = append(is.After, names[id])
	}
	if part.Result != nil && *part.Result != "" {
		is.Answer = file(answerPart, []byte(*part.Result+"\n"))
	}
	if !part.Status.IsFinished() {
		is.Copies = slices.Sorted(maps.Values(part.WorktreePaths))
	} else {
		is.Commits = slices.Sorted(maps.Values(part.CommitHashes))
	}
	if against := whatIsAgainst(part); against != "" {
		is.Against = file(againstPart, []byte(against+"\n"))
	}
	shown, err := lead.store.Evidence(part.ID)
	if err != nil || len(shown) == 0 {
		return files, err
	}
	for i := range shown {
		if shown[i].File != "" {
			shown[i].File = filepath.Join(string(lead.store.EvidencePictures(part.ID)), shown[i].File)
		}
	}
	content, err := evidence.Write(shown)
	if err != nil {
		return nil, err
	}
	is.Evidence = file(evidence.FileName, content)
	return files, nil
}

// whatIsAgainst returns what a part has been told last about its work and has not answered to.
func whatIsAgainst(part *store.Task) string {
	for _, m := range part.WaitingMessages() {
		if m.From.Kind == store.FromWallfacer && (m.About == store.AboutCheck || m.About == store.AboutConflict || m.About == store.AboutVerdict) {
			return m.Text
		}
	}
	return ""
}

// partNames returns the names of parts by their IDs.
func partNames(all []store.Task) map[string]string {
	names := make(map[string]string, len(all))
	for _, part := range all {
		names[part.ID.String()] = part.Part.Name
	}
	return names
}

// sayState says how far a part is, in the words that a plan uses for it.
func sayState(s *store.Store, part *store.Task) string {
	if part.Status == store.TaskStatusCommitting {
		return "is merged next"
	}
	switch stateOf(s, part) {
	case parts.Queued:
		return "not begun"
	case parts.Working:
		return "at work"
	case parts.Done:
		return "done"
	case parts.Cancelled:
		return "cancelled"
	}
	if part.WaitsForAnswer() {
		return "has asked the lead something"
	}
	return "blocked"
}

// stateOf returns how far a part is, as far as that decides what its lead can change.
func stateOf(s *store.Store, part *store.Task) parts.State {
	switch {
	case part.Status == store.TaskStatusDone:
		return parts.Done
	case part.Status == store.TaskStatusCancelled:
		return parts.Cancelled
	case !part.HasBegun():
		return parts.Queued
	case s.Goes(part):
		return parts.Working
	}
	return parts.Halted
}
