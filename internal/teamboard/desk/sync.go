// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package desk

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/wallfacer/internal/logger"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/store"
	"latere.ai/x/wallfacer/internal/teamboard"
	"latere.ai/x/wallfacer/internal/teamboard/client"

	joining "latere.ai/x/wallfacer/internal/joining/client"
)

// mostRounds is how often the sides are compared at once. What one round has changed can be
// a reason for the next, such as a task that is there now for others to wait for.
const mostRounds = 4

// Sync brings the two sides together. It asks the server first when that may have news,
// and otherwise compares what is here with what the server has said last.
func (d *Desk) Sync(ctx context.Context, ask bool) error {
	d.step.Lock()
	defer d.step.Unlock()
	if d.over {
		return nil
	}
	if ask {
		clear(d.refused)
		d.written.Store(true) // people edit the files with other programs, too
		if err := d.look(ctx); err != nil {
			return errors.Join(err, d.loseNotes())
		}
	}
	for range mostRounds {
		did, err := d.compare(ctx)
		if err != nil {
			return d.hear(ctx, teamboard.View{}, err)
		}
		if !did {
			return nil
		}
		if err := d.look(ctx); err != nil {
			return err
		}
	}
	return nil
}

// A round is one comparison.
type round struct {
	*Desk
	me    string
	cards map[string]teamboard.Task
	mine  map[string]*store.Task // the tasks here that are on the board, by their IDs there
	trash map[string]*store.Task // those of them that the person has deleted here
	left  map[string]*store.Task // those that somebody else had last
	all   []store.Task           // every task here
	did   bool

	projects []teamboard.Project // those of the board
	notesOf  int64               // the revision at which a note of the board changed last
}

func (d *Desk) compare(ctx context.Context) (did bool, err error) {
	state, view, cards := d.now()
	if state != Here {
		return false, nil
	}
	r, err := d.gather(ctx)
	if err != nil {
		return false, err
	}
	r.me, r.cards, r.projects, r.notesOf = view.You, cards, view.Projects, view.NotesAt
	for _, step := range []func(context.Context) error{r.sameProjects, r.sameNotes, r.takeUp, r.goAlong, r.publish, r.order} {
		if err := step(ctx); err != nil {
			return r.did, err
		}
	}
	return r.did, nil
}

// gather returns a round that knows the tasks here.
func (d *Desk) gather(ctx context.Context) (*round, error) {
	r := &round{Desk: d, mine: map[string]*store.Task{}, trash: map[string]*store.Task{}, left: map[string]*store.Task{}}
	r.all = d.tasks.TasksForPrincipal(ctx, nil, true)
	for i := range r.all {
		switch t := &r.all[i]; {
		case t.IsOn(d.board):
			r.mine[t.Shared.ID] = t
		case t.HasLeft() && t.Shared.Board == d.board:
			r.left[t.Shared.ID] = t
		}
	}
	deleted, err := d.tasks.ListDeletedTasks(ctx)
	if err != nil {
		return nil, err
	}
	for i := range deleted {
		if t := &deleted[i]; t.IsOn(d.board) {
			r.trash[t.Shared.ID] = t
		}
	}
	return r, nil
}

// try does something about one task, project or note. A server that does not go along with it
// is not asked again at once, and stops nothing else. A server that is away does.
func (r *round) try(ctx context.Context, id string, do func() error) error {
	if r.refused[id] {
		return nil
	}
	err := do()
	if err == nil {
		return nil
	}
	if isAway(ctx, err) {
		return err
	}
	_, refused := errors.AsType[*joining.Refusal](err)
	r.refused[id] = true
	r.did = r.did || refused // what it says about the task may be another thing by now
	logger.Handler.WarnContext(ctx, "something here and on the board of the team is not the same for now", "what", id, "error", err)
	return nil
}

// isAway reports whether a failure is about the server and not about what it was asked.
func isAway(ctx context.Context, err error) bool {
	_, away := errors.AsType[*joining.Away](err)
	return away || ctx.Err() != nil || errors.Is(err, joining.ErrGone) || errors.Is(err, client.ErrNoServer)
}

// takeUp makes a task here of each that is the person's and that no other computer of
// theirs works on.
func (r *round) takeUp(ctx context.Context) error {
	cards := slices.Collect(func(yield func(teamboard.Task) bool) {
		for _, c := range r.cards {
			if c.Owner == r.me && !c.Gone && !c.IsOver() && c.Carried != teamboard.Elsewhere && (r.mine[c.ID] == nil || c.Carried == teamboard.Nowhere) && !yield(c) {
				return
			}
		}
	})
	// The last first: a new task here is put on top of the others.
	slices.SortFunc(cards, func(a, b teamboard.Task) int { return cmp.Compare(b.Position, a.Position) })
	for _, c := range cards {
		if err := r.try(ctx, c.ID, func() error {
			if c.Carried == teamboard.Nowhere {
				if _, err := r.at.Own(ctx, r.board, c.ID, teamboard.OwnerChange{Do: teamboard.Carry}); err != nil {
					return err
				}
				r.did = true
			}
			switch {
			case r.mine[c.ID] != nil:
				return nil
			case r.trash[c.ID] != nil:
				r.did = true
				return r.at.Report(ctx, r.board, c.ID, r.calledOff(r.trash[c.ID]))
			}
			return r.begin(ctx, c)
		}); err != nil {
			return err
		}
	}
	return nil
}

// calledOff is how a task stands that the person has deleted here.
func (r *round) calledOff(t *store.Task) teamboard.Standing {
	return teamboard.Standing{Status: teamboard.Cancelled, Since: t.UpdatedAt}
}

func (r *round) begin(ctx context.Context, c teamboard.Task) error {
	detail, err := r.at.Task(ctx, r.board, c.ID)
	if err != nil {
		return err
	}
	if before := r.left[c.ID]; before != nil && len(detail.Work) == 0 {
		return r.goOn(ctx, before, detail)
	}
	id, err := uuid.Parse(c.ID)
	if err != nil {
		return fmt.Errorf("the task has no ID that it could have here: %w", err)
	}
	if r.tasks.Knows(id) { // it has been here before
		id = uuid.New()
	}
	text, shared, err := r.textFrom(ctx, detail, nil)
	if err != nil {
		return err
	}
	r.did = true
	if err := r.here.Begin(ctx, store.TaskCreateOptions{
		ID: id, Title: text.Title, Prompt: text.Prompt, Criteria: text.Criteria, Project: text.Project, Tags: text.Tags, DependsOn: text.DependsOn,
		Files: text.Files, Shared: &shared,
	}, detail.Work); err != nil {
		return err
	}
	t, err := r.tasks.GetTask(ctx, id)
	if err != nil {
		return err
	}
	r.mine[c.ID] = t
	return r.takeMessages(ctx, t, detail)
}

// goOn has a task go on that somebody else had for a while, who has left no work.
func (r *round) goOn(ctx context.Context, t *store.Task, detail teamboard.Detail) error {
	if err := r.takeText(ctx, t, detail); err != nil {
		return err
	}
	r.did = true
	r.mine[detail.ID] = t
	return r.takeMessages(ctx, t, detail)
}

// goAlong brings each task that is on both sides up to date.
func (r *round) goAlong(ctx context.Context) error {
	for id, t := range r.mine {
		if err := r.try(ctx, id, func() error { return r.goAlongWith(ctx, id, t) }); err != nil {
			return err
		}
	}
	return nil
}

func (r *round) goAlongWith(ctx context.Context, id string, t *store.Task) error {
	c, there := r.cards[id]
	left := !there || !c.Gone && c.HasLeft(time.Now())
	stands, _ := r.here.Stands(ctx, t).Cleaned()
	switch {
	case left && stands.IsOver():
		return nil // it was done long enough ago
	case left:
		// The board shows for a while only what is over, and this one goes on.
		err := r.at.Report(ctx, r.board, id, stands)
		if client.IsRefused(err, "not_found") {
			return r.letGo(ctx, t)
		}
		if err != nil {
			return err
		}
		r.did = true
		// Its files have left the board with it, and are given again in the next round.
		again := *t.Shared
		again.Files = nil
		return r.tasks.SetShared(ctx, t.ID, &again)
	case c.Gone, c.Owner != r.me, c.Carried == teamboard.Elsewhere:
		return r.letGo(ctx, t)
	}
	if err := r.sameText(ctx, t, c); err != nil {
		return err
	}
	if c.Equal(stands) {
		return nil
	}
	r.did = true
	return r.at.Report(ctx, r.board, id, stands)
}

func (r *round) letGo(ctx context.Context, t *store.Task) error {
	// First, so that it is not taken for a new one when the rest fails.
	if err := r.leave(ctx, t); err != nil {
		return err
	}
	if err := r.waitForOther(ctx, t); err != nil {
		return err
	}
	return r.here.LetGo(ctx, t, false)
}

// leave stores that a task is not the person's any more. What t says stays as it was.
func (r *round) leave(ctx context.Context, t *store.Task) error {
	left := *t.Shared
	left.Left = true
	delete(r.mine, left.ID)
	return r.tasks.SetShared(ctx, t.ID, &left)
}

// waitForOther has the tasks here that wait for a task go on doing so when it is
// somebody else's.
func (r *round) waitForOther(ctx context.Context, t *store.Task) error {
	for _, o := range r.mine {
		if !slices.Contains(o.DependsOn, t.ID.String()) {
			continue
		}
		o.DependsOn = slices.DeleteFunc(slices.Clone(o.DependsOn), func(on string) bool { return on == t.ID.String() })
		o.Shared.Needs = append(o.Shared.Needs, t.Shared.ID)
		same := store.SharedText{
			Title: o.Title, Prompt: o.Prompt, Criteria: o.Criteria, Project: o.Project, Tags: o.Tags, DependsOn: o.DependsOn, Files: r.filesOf(o),
		}
		if err := r.tasks.TakeText(ctx, o.ID, same, *o.Shared); err != nil {
			return err
		}
	}
	return nil
}

// sameText takes over the text that is newer, and what was said.
func (r *round) sameText(ctx context.Context, t *store.Task, c teamboard.Task) error {
	mine, ok := r.textOf(t).Cleaned()
	changed := ok && sumOf(mine) != t.Shared.Sum
	if c.Version == t.Shared.Version && c.Messages <= t.Shared.Messages {
		if !changed && !owesFiles(t) || c.IsOver() {
			return nil
		}
		now := *t.Shared
		now.Files = maps.Clone(now.Files)
		if err := r.giveFiles(ctx, t, &now); err != nil {
			return err
		}
		if changed {
			k, err := r.at.Edit(ctx, r.board, c.ID, teamboard.TextChange{Text: mine, Version: c.Version})
			if err != nil {
				return err
			}
			now.Version, now.Sum = k.Version, sumOf(mine)
		}
		r.did = true
		return r.tasks.SetShared(ctx, t.ID, &now)
	}
	detail, err := r.at.Task(ctx, r.board, c.ID)
	if err != nil {
		return err
	}
	if detail.Version != t.Shared.Version {
		if changed && (mine.Text != detail.Wrote.Text || mine.Criteria != detail.Wrote.Criteria) {
			r.keepMine(ctx, t, mine)
		}
		if err := r.takeText(ctx, t, detail); err != nil {
			return err
		}
	}
	return r.takeMessages(ctx, t, detail)
}

func (r *round) takeText(ctx context.Context, t *store.Task, detail teamboard.Detail) error {
	text, shared, err := r.textFrom(ctx, detail, t)
	if err != nil {
		return err
	}
	return r.tasks.TakeText(ctx, t.ID, text, shared)
}

// keepMine puts a text that was changed here, while somebody else has changed it too, into the
// history of the task.
func (r *round) keepMine(ctx context.Context, t *store.Task, mine teamboard.Text) {
	said := "The text was changed here and on the board of the team at the same time. That of the board counts. This was the text here:\n\n" + mine.Text
	if mine.Criteria != "" {
		said += "\n\n" + mine.Criteria
	}
	if err := r.tasks.InsertEvent(ctx, t.ID, store.EventTypeSystem, map[string]string{"result": said}); err != nil {
		logger.Handler.WarnContext(ctx, "a text that was changed on both sides is lost here", "task", t.ID, "error", err)
	}
}

// takeMessages puts what was said on the board on the task here.
func (r *round) takeMessages(ctx context.Context, t *store.Task, detail teamboard.Detail) error {
	for _, e := range detail.Entries {
		id, err := uuid.Parse(e.ID)
		if e.What != teamboard.Said || err != nil {
			continue
		}
		said := store.Remark{ID: id, Text: e.Text, Sent: e.At}
		if e.Person != r.me {
			said.Person, said.Name = e.Person, r.Person(e.Person)
		}
		if err := r.tasks.AddRemark(ctx, t.ID, said); err != nil {
			return err
		}
	}
	now, err := r.tasks.GetTask(ctx, t.ID)
	if err != nil || now.Shared.Messages == detail.Messages {
		return err
	}
	now.Shared.Messages = detail.Messages
	return r.tasks.SetShared(ctx, t.ID, now.Shared)
}

// publish puts the tasks on the board that are only here and that are not over.
func (r *round) publish(ctx context.Context) error {
	var open []*store.Task
	for i := range r.all {
		if t := &r.all[i]; r.isNew(t) {
			open = append(open, t)
		}
	}
	slices.SortFunc(open, func(a, b *store.Task) int { return cmp.Or(a.Position-b.Position, a.CreatedAt.Compare(b.CreatedAt)) })
	for len(open) > 0 {
		// Those that others wait for come first, so that the others can name them.
		i := max(0, slices.IndexFunc(open, func(t *store.Task) bool {
			return !slices.ContainsFunc(open, func(o *store.Task) bool { return slices.Contains(t.DependsOn, o.ID.String()) })
		}))
		t := open[i]
		open = slices.Delete(open, i, i+1)
		if err := r.try(ctx, t.ID.String(), func() error { return r.write(ctx, t) }); err != nil {
			return err
		}
	}
	return nil
}

func (r *round) isNew(t *store.Task) bool {
	return !t.Archived && !t.IsRoutine() && !t.IsHarnessTest() && (t.Shared == nil || t.Shared.Board != r.board) &&
		t.Status != store.TaskStatusDone && t.Status != store.TaskStatusCancelled
}

func (r *round) write(ctx context.Context, t *store.Task) error {
	text, ok := r.textOf(t).Cleaned()
	if !ok {
		return errors.New("its text is longer than one on a board of the team can be")
	}
	id := t.ID
	if t.Shared != nil { // another board can still have it under this ID
		id = uuid.New()
	}
	on := &store.Shared{Board: r.board}
	if err := r.giveFiles(ctx, t, on); err != nil {
		return err
	}
	stands := r.here.Stands(ctx, t)
	k, err := r.at.Write(ctx, r.board, teamboard.NewTask{Text: text, Mine: true, ID: id.String(), Standing: &stands})
	if err != nil {
		return err
	}
	r.did = true
	on.ID, on.Version, on.Sum = k.ID, k.Version, sumOf(text)
	t.Shared = on
	r.mine[k.ID] = t
	return r.tasks.SetShared(ctx, t.ID, t.Shared)
}

// order gives the tasks of the backlog here the places that they have on the board.
func (r *round) order(ctx context.Context) error {
	for id, t := range r.mine {
		if c, there := r.cards[id]; there && t.Status == store.TaskStatusBacklog && c.Status == teamboard.Backlog && t.Position != int(c.Position) {
			if err := r.try(ctx, id, func() error { return r.tasks.UpdateTaskPosition(ctx, t.ID, int(c.Position)) }); err != nil {
				return err
			}
		}
	}
	return nil
}

// textOf returns the text of a task here as the board has it.
func (r *round) textOf(t *store.Task) teamboard.Text {
	text := teamboard.Text{Title: t.Title, Text: t.Prompt, Criteria: t.Criteria, Project: t.Project, Tags: t.Tags}
	if t.IsOn(r.board) {
		text.Needs, text.Files = slices.Clone(t.Shared.Needs), namedBy(t, t.Shared)
	} else {
		text.Files = namedBy(t, nil)
	}
	for there, o := range r.mine {
		if slices.Contains(t.DependsOn, o.ID.String()) {
			text.Needs = append(text.Needs, there)
		}
	}
	return text
}

// textFrom returns the text on the board as a task here has it, which is before or nil.
func (r *round) textFrom(ctx context.Context, d teamboard.Detail, before *store.Task) (store.SharedText, store.Shared, error) {
	text := store.SharedText{Title: d.Wrote.Title, Prompt: d.Wrote.Text, Criteria: d.Wrote.Criteria, Project: d.Wrote.Project, Tags: d.Wrote.Tags}
	wrote, _ := d.Wrote.Cleaned()
	shared := store.Shared{Board: r.board, ID: d.ID, Version: d.Version, Sum: sumOf(wrote)}
	var err error
	if text.Files, err = r.takeFiles(ctx, d.Wrote.Files, before, &shared); err != nil {
		return text, shared, err
	}
	if before != nil {
		shared.Messages = before.Shared.Messages
		was, _ := r.textOf(before).Cleaned()
		tells := was.Text != wrote.Text || was.Criteria != wrote.Criteria || !sameFiles(before.Files, text.Files)
		if shared.ChangedBy = before.Shared.ChangedBy; d.ChangedBy != r.me && tells {
			shared.ChangedBy = d.ChangedBy
		}
		// What only this computer knows of stays.
		on := map[string]bool{}
		for _, o := range r.mine {
			on[o.ID.String()] = true
		}
		text.DependsOn = slices.DeleteFunc(slices.Clone(before.DependsOn), func(id string) bool { return on[id] })
	}
	for _, need := range d.Wrote.Needs {
		if o := r.mine[need]; o != nil {
			text.DependsOn = append(text.DependsOn, o.ID.String())
		} else {
			shared.Needs = append(shared.Needs, need)
		}
	}
	return text, shared, nil
}

// sumOf names a text, so that one that was changed is known.
func sumOf(text teamboard.Text) string {
	text.Files = byID(text.Files)
	all, err := json.Marshal(text, jsonopt.Write)
	if err != nil {
		// It has nothing but strings.
		all = []byte(strings.Join([]string{text.Title, text.Text, text.Criteria}, "\x00"))
	}
	sum := sha256.Sum256(all)
	return hex.EncodeToString(sum[:])
}
