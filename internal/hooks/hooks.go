// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package hooks is what a person has set to run at a moment in the life of a task, and how
// it runs. When a moment is there, and what follows from how a hook ends, is decided by
// package runner.
package hooks

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"latere.ai/x/pkg/sanitize"

	"latere.ai/x/wallfacer/internal/failure"
)

// Moment is a point in the life of a task at which hooks run.
//
//ts:export HookMoment
type Moment string

// The moments, in the order of a task.
const (
	// Made is when a working copy has its files and no agent has begun in it. A hook makes the
	// copy ready to work in, such as by installing packages.
	Made Moment = "made"
	// Done is when the agent has finished its turn and the work waits for its person. A hook
	// sees the files as they are, committed or not, and what it changes is part of the work.
	Done Moment = "done"
	// Landing is when accepted work has its turn: a hook sees exactly what is about to be
	// published, and nothing is published when it fails.
	Landing Moment = "landing"
	// Landed is when the work is on its branch. A hook has a new copy of the commit and does
	// something with it, such as to deploy it. Whatever comes of it, the work stays.
	Landed Moment = "landed"
	// Released is the same for a release that a person has made here.
	Released Moment = "released"
)

// Moments are all of them, in their order.
var Moments = []Moment{Made, Done, Landing, Landed, Released}

// IsAfter reports whether the work is with others already at the moment. An instruction is then
// a task of its own, because whatever its agent changes has to land too.
func (m Moment) IsAfter() bool { return m == Landed || m == Released }

// usualLimits has each moment, with how long a hook may take there when nothing is set.
var usualLimits = map[Moment]time.Duration{
	Made:     15 * time.Minute,
	Done:     30 * time.Minute,
	Landing:  30 * time.Minute,
	Landed:   30 * time.Minute,
	Released: 30 * time.Minute,
}

// Kind is what a hook is, and so who does it.
//
//ts:export HookKind
type Kind string

// The kinds of hooks. What starts one, what follows from how it ends, and how its runs are
// stored and shown is the same for all of them.
const (
	Command     Kind = "command"     // that runs in each repository which the task has changed
	Instruction Kind = "instruction" // that an agent follows once, for all of the work
	Review      Kind = "review"      // other agents judge all of the work, by a [Method]
)

// Method is how other agents review work.
//
//ts:export ReviewMethod
type Method string

// The methods of a review.
const (
	OneReviewer Method = "one"
	// Consensus has several reviewers look at the same time, none of whom knows of the others.
	Consensus Method = "consensus"
	// Debate has reviewers name faults and the agent that did the work answer, in rounds.
	Debate Method = "debate"
)

// usualReviewers is how many reviewers each method has when nothing is set.
var usualReviewers = map[Method]int{OneReviewer: 1, Consensus: 3, Debate: 1}

// Known reports whether there is the method.
func (m Method) Known() bool { return usualReviewers[m] > 0 }

// The limits on what can be set.
const (
	MostHooks = 20 // at one moment

	mostMinutes   = 240
	mostReviewers = 7
	mostRounds    = 20
)

// Hook is what happens at a moment: a command runs, an agent follows an instruction, or other
// agents review the work.
//
//ts:export
type Hook struct {
	Run string `json:"run,omitempty"`
	// Ask is an instruction for an agent. Then there is no command.
	Ask string `json:"ask,omitempty"`
	// Review is how the work is reviewed. It is for [Landing] alone, once in a list.
	Review Method `json:"review,omitempty"`
	// Reviewers has the model of each reviewer. Without a model one runs on what the settings
	// have for reviews, or on another provider when there are several. Without any reviewers
	// there are as many as is usual for the method.
	Reviewers []string `json:"reviewers,omitempty"`
	// All has a consensus pass only when all reviewers pass the work, and not most of them.
	All bool `json:"all,omitzero"`
	// Rounds is how often a debate goes from a reviewer to the agent and back at most, and
	// Tokens how many it may use, about. 0 is what is usual.
	Rounds int `json:"rounds,omitzero"`
	Tokens int `json:"tokens,omitzero"`
	// Changes lets the agent change files. It is for an instruction, and not possible at
	// [Landing]: nobody has seen what is about to be published then.
	Changes bool `json:"changes,omitzero"`
	// Model is what the agent of an instruction runs on. Empty is that of the task.
	Model string `json:"model,omitempty"`
	// Name is for the person. Without one a hook is called by its command, or by the beginning
	// of its instruction.
	Name string `json:"name,omitempty"`
	// Within is the folder below the repository in which the command runs, with slashes, or
	// empty.
	Within string `json:"within,omitempty"`
	// Windows is the command there, where it is another one.
	Windows string `json:"windows,omitempty"`
	// Again are files of the repository, with slashes. At Made, the hook runs again in a copy
	// where one of them has changed, such as a lock file.
	Again []string `json:"again,omitempty"`
	// Minutes is how long the hook may take. 0 is the usual limit.
	Minutes int `json:"minutes,omitzero"`
	// Variables is the full path of a file with variables for the command, such as the secrets
	// of a deployment. It is only for the moments after the work has landed, because an agent
	// sees what a command prints before. A repository cannot name one.
	Variables string `json:"variables,omitempty" yaml:"-"`
}

// Hooks are those of each moment, in the order in which they run. A moment with an empty list
// has been set, to nothing.
type Hooks map[Moment][]Hook

// Line is the command that runs on this computer.
func (h Hook) Line() string {
	if runtime.GOOS == "windows" {
		return cmp.Or(h.Windows, h.Run)
	}
	return h.Run
}

// Kind is what the hook is.
func (h Hook) Kind() Kind {
	switch {
	case h.Review != "":
		return Review
	case h.Ask != "":
		return Instruction
	}
	return Command
}

// ReviewIn returns the review in a list, and with false the usual one when there is none.
func ReviewIn(list []Hook) (Hook, bool) {
	if at := slices.IndexFunc(list, func(h Hook) bool { return h.Kind() == Review }); at >= 0 {
		return list[at], true
	}
	return Hook{Review: OneReviewer}, false
}

// Seats returns the model of each reviewer, which is empty where nobody has chosen one.
func (h Hook) Seats() []string {
	if len(h.Reviewers) == 0 {
		return make([]string, usualReviewers[h.Review])
	}
	return h.Reviewers
}

// mostLabel is how long the beginning of an instruction is that names it, in characters.
const mostLabel = 60

// Label is what the hook is called.
func (h Hook) Label() string {
	if h.Review != "" {
		return "Review"
	}
	if h.Name != "" || h.Ask == "" {
		return cmp.Or(h.Name, h.Line())
	}
	first, _, _ := strings.Cut(h.Ask, "\n")
	return sanitize.Truncate(strings.TrimSpace(first), mostLabel)
}

// Of tells what runs from everything else that could: two hooks with the same Of do the same
// in the same place. Work that was reviewed by one method is not reviewed again by another.
func (h Hook) Of() string {
	what := h.Within + "\n" + h.Line()
	if h.Variables != "" {
		what += "\x00" + h.Variables
	}
	switch h.Kind() {
	case Review:
		return string(Review)
	case Instruction:
		what = fmt.Sprintf("%s\n%t\n%s", h.Model, h.Changes, h.Ask)
	}
	sum := sha256.Sum256([]byte(what))
	return hex.EncodeToString(sum[:8])
}

// Limit is how long the hook may take at a moment.
func (h Hook) Limit(at Moment) time.Duration {
	return cmp.Or(time.Duration(h.Minutes)*time.Minute, usualLimits[at])
}

// Seen returns what tells the files of Again as they are in dir from how they were at another
// time.
func (h Hook) Seen(dir string) (string, error) {
	sum := sha256.New()
	for _, name := range h.Again {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("read whether a file has changed: %w", err)
		}
		_, _ = fmt.Fprintf(sum, "%s %t %d\n%s", name, err == nil, len(content), content) // a sum takes everything
	}
	return hex.EncodeToString(sum.Sum(nil)[:8]), nil
}

// The reasons why hooks are not taken.
var (
	ErrMoment  = errors.New("there is no such moment")
	ErrRun     = errors.New("a hook has no command and no instruction")
	ErrBoth    = errors.New("a hook has a command and an instruction")
	ErrAsk     = errors.New("a hook has an instruction before an agent can work")
	ErrChanges = errors.New("a hook changes files when it is too late for that")
	ErrWithin  = errors.New("a hook runs outside of its repository")
	ErrAgain   = errors.New("a hook runs again for a file outside of its repository")
	ErrMinutes = errors.New("a hook has a limit that cannot be kept")
	ErrMany    = errors.New("a moment has too many hooks")
	ErrMethod  = errors.New("a review has a method that there is not")
	ErrReview  = errors.New("a review is not the only one before the merge")
	ErrSeats   = errors.New("a review has reviewers that its method cannot have")
	ErrRounds  = errors.New("a review has a limit that cannot be kept")
	ErrEarly   = errors.New("a hook has a file with variables while agents see its output")
	ErrPath    = errors.New("a hook has a file with variables whose folder is not known")
)

// NotTaken is a hook that is not taken, by its place.
type NotTaken struct {
	Moment Moment
	At     int   // in the list, from 1; 0 when it is about the whole list
	Err    error // one of the reasons
}

func (e *NotTaken) Error() string {
	if e.At == 0 {
		return fmt.Sprintf("%s: %v", e.Moment, e.Err)
	}
	return fmt.Sprintf("hook %d of %s: %v", e.At, e.Moment, e.Err)
}

func (e *NotTaken) Unwrap() error { return e.Err }

// Tidy returns the hooks without the space around what a person typed. The error is a
// [*NotTaken] when one of them cannot run.
func (h Hooks) Tidy() (Hooks, error) {
	tidy := make(Hooks, len(h))
	for _, moment := range slices.Sorted(maps.Keys(h)) {
		list := h[moment]
		_, known := usualLimits[moment]
		switch {
		case !known:
			return nil, &NotTaken{moment, 0, ErrMoment}
		case len(list) > MostHooks:
			return nil, &NotTaken{moment, 0, ErrMany}
		}
		tidy[moment] = make([]Hook, 0, len(list))
		reviews := 0
		for at, hook := range list {
			if hook.Kind() == Review {
				reviews++
			}
			hook, err := hook.tidy()
			switch {
			case err != nil:
			case hook.Kind() == Review && (moment != Landing || reviews > 1):
				err = ErrReview
			case hook.Kind() == Instruction && moment == Made:
				err = ErrAsk
			case hook.Changes && moment == Landing:
				err = ErrChanges
			case hook.Variables != "" && !moment.IsAfter():
				err = ErrEarly
			}
			if err != nil {
				return nil, &NotTaken{moment, at + 1, err}
			}
			if moment.IsAfter() && hook.Kind() == Instruction {
				hook.Changes, hook.Minutes = false, 0 // it is a task, which has its own
			}
			tidy[moment] = append(tidy[moment], hook)
		}
	}
	return tidy, nil
}

// tidy leaves out what does not belong to the kind of the hook.
func (h Hook) tidy() (Hook, error) {
	for _, text := range []*string{&h.Run, &h.Ask, &h.Name, &h.Windows, &h.Model, &h.Variables} {
		*text = strings.TrimSpace(*text)
	}
	if h.Kind() == Review {
		return h.tidyReview()
	}
	h.Reviewers, h.All, h.Rounds, h.Tokens = nil, false, 0, 0
	h.Within = path.Clean(filepath.ToSlash(strings.TrimSpace(h.Within)))
	if h.Kind() == Instruction {
		h.Within, h.Windows, h.Again, h.Variables = ".", "", nil, ""
	} else {
		h.Model, h.Changes = "", false
	}
	h.Again = slices.Clone(h.Again)
	for at, name := range h.Again {
		h.Again[at] = path.Clean(filepath.ToSlash(strings.TrimSpace(name)))
	}
	h.Again = slices.DeleteFunc(h.Again, func(name string) bool { return name == "." }) // an empty one
	switch {
	case h.Run == "" && h.Ask == "":
		return h, ErrRun
	case h.Run != "" && h.Ask != "":
		return h, ErrBoth
	case !filepath.IsLocal(filepath.FromSlash(h.Within)):
		return h, ErrWithin
	case slices.ContainsFunc(h.Again, func(name string) bool { return !filepath.IsLocal(filepath.FromSlash(name)) }):
		return h, ErrAgain
	case h.Minutes < 0 || h.Minutes > mostMinutes:
		return h, ErrMinutes
	case h.Variables != "" && !filepath.IsAbs(h.Variables) && !strings.HasPrefix(filepath.ToSlash(h.Variables), "~/"):
		return h, ErrPath
	}
	if h.Within == "." {
		h.Within = ""
	}
	return h, nil
}

func (h Hook) tidyReview() (Hook, error) {
	switch {
	case !h.Review.Known():
		return h, fmt.Errorf("%w: %q", ErrMethod, h.Review)
	case h.Run != "" || h.Ask != "":
		return h, ErrBoth
	case len(h.Reviewers) > mostReviewers, h.Review == OneReviewer && len(h.Reviewers) > 1:
		return h, ErrSeats
	case h.Rounds < 0 || h.Rounds > mostRounds || h.Tokens < 0:
		return h, ErrRounds
	case h.Minutes < 0 || h.Minutes > mostMinutes:
		return h, ErrMinutes
	}
	tidy := Hook{Review: h.Review, Minutes: h.Minutes}
	for _, model := range h.Reviewers {
		tidy.Reviewers = append(tidy.Reviewers, strings.TrimSpace(model))
	}
	if slices.Equal(tidy.Reviewers, make([]string, usualReviewers[h.Review])) {
		tidy.Reviewers = nil // what is usual, whatever that is later
	}
	switch h.Review {
	case Consensus:
		tidy.All = h.All
	case Debate:
		tidy.Rounds, tidy.Tokens = h.Rounds, h.Tokens
	}
	return tidy, nil
}

var (
	failMoment = failure.New(http.StatusUnprocessableEntity, "hook_moment_unknown",
		"Hooks cannot run at this moment.")
	failRun = failure.New(http.StatusUnprocessableEntity, "hook_without_command",
		"Enter a command or an instruction.")
	failBoth = failure.New(http.StatusUnprocessableEntity, "hook_command_and_instruction",
		"Enter a command or an instruction, not both.")
	failAsk = failure.New(http.StatusUnprocessableEntity, "hook_instruction_too_early",
		"An agent cannot work at this moment. Enter a command.")
	failChanges = failure.New(http.StatusUnprocessableEntity, "hook_changes_too_late",
		"An agent cannot change files at this moment.")
	failWithin = failure.New(http.StatusUnprocessableEntity, "hook_outside_repository",
		"The folder must be inside the repository.")
	failAgain = failure.New(http.StatusUnprocessableEntity, "hook_file_outside_repository",
		"The files must be inside the repository.")
	failMinutes = failure.New(http.StatusUnprocessableEntity, "hook_minutes_invalid",
		fmt.Sprintf("Enter a time limit between 1 and %d minutes.", mostMinutes))
	failMany = failure.New(http.StatusUnprocessableEntity, "hooks_too_many",
		fmt.Sprintf("No more than %d hooks can run at the same moment.", MostHooks))
	failMethod = failure.New(http.StatusUnprocessableEntity, "review_method_unknown",
		"Choose how to review the work.")
	failReview = failure.New(http.StatusUnprocessableEntity, "review_misplaced",
		"Only one review can run, before the merge.")
	failSeats = failure.New(http.StatusUnprocessableEntity, "reviewers_invalid",
		fmt.Sprintf("Choose between 1 and %d reviewers.", mostReviewers))
	failRounds = failure.New(http.StatusUnprocessableEntity, "review_limit_invalid",
		fmt.Sprintf("Enter between 1 and %d rounds, and a token limit of 0 or more.", mostRounds))
	failEarly = failure.New(http.StatusUnprocessableEntity, "hook_variables_too_early",
		"An environment file can only be used after merging or after a release.")
	failPath = failure.New(http.StatusUnprocessableEntity, "hook_variables_path_invalid",
		"Enter the full path of the environment file.")
)

// Failure returns how to answer a request with hooks that were refused here, and false when
// err is about something else.
func Failure(err error) (failure.Failure, bool) {
	for reason, answer := range map[error]failure.Failure{
		ErrMoment: failMoment, ErrRun: failRun, ErrBoth: failBoth, ErrAsk: failAsk, ErrChanges: failChanges, ErrWithin: failWithin, ErrAgain: failAgain, ErrMinutes: failMinutes, ErrMany: failMany, ErrEarly: failEarly, ErrPath: failPath,
		ErrMethod: failMethod, ErrReview: failReview, ErrSeats: failSeats, ErrRounds: failRounds,
	} {
		if errors.Is(err, reason) {
			return answer, true
		}
	}
	return failure.Failure{}, false
}
