// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

// Package analytics works out what was spent, when, and on what. Every page that
// shows costs reads them from here, so that they agree: a cost belongs to the
// local day of the turn that spent it, each task is counted once, and the rows
// of a table add up to its total.
package analytics

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"latere.ai/x/wallfacer/internal/store"
)

// Unattributed is the row for what no activity, folder or status accounts for.
const Unattributed = "unattributed"

// chartDays is the length of the daily chart when all time is asked for.
const chartDays = 30

// Period is a number of whole days that ends with today, or all time.
type Period struct {
	days int
	now  time.Time
}

// Last returns the period of the given number of days up to now, in the time
// zone of now. No days stand for all time.
func Last(days int, now time.Time) Period { return Period{days: days, now: now} }

// Since returns when the period begins, and the zero time for all time.
func (p Period) Since() time.Time {
	if p.days == 0 {
		return time.Time{}
	}
	return p.day(p.days-1, 0)
}

// Includes reports whether at is in the period.
func (p Period) Includes(at time.Time) bool { return !at.Before(p.Since()) }

// Date returns the calendar day of at, as "2006-01-02".
func (p Period) Date(at time.Time) string {
	return at.In(p.now.Location()).Format(time.DateOnly)
}

// Dates returns the days of the daily chart, the oldest first: those of the
// period, or the last 30 when the period is all time.
func (p Period) Dates() []string {
	dates := make([]string, cmp.Or(p.days, chartDays))
	for i := range dates {
		// At noon, which every day has: some lack an hour after midnight.
		dates[i] = p.Date(p.day(len(dates)-1-i, 12))
	}
	return dates
}

func (p Period) day(ago, hour int) time.Time {
	y, m, d := p.now.Date()
	return time.Date(y, m, d-ago, hour, 0, 0, 0, p.now.Location())
}

// Task is a task with the records of its turns, and with its parts, whose costs are its own.
type Task struct {
	store.Task

	Turns []store.TurnUsageRecord
	Parts []Task
}

// Row is what one line of a table adds up.
type Row struct {
	store.TaskUsage

	Count int // of tasks, and of rounds in the rows of the chats and the notes
}

// Day is what was spent on one calendar day.
type Day struct {
	Date string
	store.TaskUsage

	ByOutcome map[Outcome]float64 // in dollars, and addss up to the cost of the day
}

// TaskCost is what one task spent.
type TaskCost struct {
	Task    *store.Task
	CostUSD float64
}

// Report is what was spent in a period.
type Report struct {
	Total store.TaskUsage
	Tasks int

	// The rows of each of these add up to Total.
	ByStatus   map[store.TaskStatus]Row
	ByActivity map[store.SandboxActivity]Row
	ByFolder   map[string]Row
	ByOutcome  map[Outcome]Row

	ByFailure map[store.FailureCategory]Row // only tasks that failed at some time
	Days      []Day
	TopTasks  []TaskCost
	InVain    []TaskCost // those that spent the most and failed or were dropped
}

// spending is an amount that was spent at one time on one activity.
type spending struct {
	at       time.Time
	activity store.SandboxActivity
	outcome  Outcome
	usage    store.TaskUsage
}

// Of reports what tasks and chats spent in a period, and the write-ups of notes, whose
// rounds are among those of the chats. folders are those of the
// workspace, in its order; a task that works in several is counted under the
// first of them, which is where its agent runs. Harness tests are left out.
func Of(p Period, folders []string, tasks []Task, chats []store.TurnUsageRecord) Report {
	r := Report{
		ByStatus:   map[store.TaskStatus]Row{},
		ByActivity: map[store.SandboxActivity]Row{},
		ByFolder:   map[string]Row{},
		ByOutcome:  map[Outcome]Row{},
		ByFailure:  map[store.FailureCategory]Row{},
	}
	days := map[string]*Day{}
	for _, date := range p.Dates() {
		days[date] = &Day{Date: date, ByOutcome: map[Outcome]float64{}}
	}
	spend := func(s spending) {
		r.Total.Add(s.usage)
		if day := days[p.Date(s.at)]; day != nil {
			day.Add(s.usage)
			day.ByOutcome[s.outcome] += s.usage.CostUSD
		}
	}
	var costs []TaskCost

	for i := range tasks {
		t := &tasks[i]
		var total store.TaskUsage
		byActivity := map[store.SandboxActivity]store.TaskUsage{}
		outcome := outcomeOf(&t.Task)
		all := spendings(t, outcome)
		for _, s := range all {
			if !p.Includes(s.at) {
				continue
			}
			spend(s)
			total.Add(s.usage)
			u := byActivity[s.activity]
			u.Add(s.usage)
			byActivity[s.activity] = u
		}
		// A task that spent nothing is part of all time and of no other period.
		if len(byActivity) == 0 && (p.days > 0 || len(all) > 0) {
			continue
		}
		r.Tasks++
		add(r.ByStatus, t.Status, total, 1)
		if len(byActivity) > 0 {
			add(r.ByOutcome, outcome, total, 1)
		}
		add(r.ByFolder, folderOf(&t.Task, folders), total, 1)
		for activity, u := range byActivity {
			add(r.ByActivity, activity, u, 1)
		}
		if category := lastFailure(&t.Task); category != "" {
			add(r.ByFailure, category, total, 1)
		}
		costs = append(costs, TaskCost{Task: &t.Task, CostUSD: total.CostUSD})
	}

	for _, round := range chats {
		if !p.Includes(round.Timestamp) {
			continue
		}
		u := round.Usage()
		spend(spending{at: round.Timestamp, outcome: Other, usage: u})
		add(r.ByActivity, round.SubAgent, u, 1)
		add(r.ByStatus, Unattributed, u, 0)
		add(r.ByFolder, Unattributed, u, 0)
		add(r.ByOutcome, Other, u, 0)
	}

	for _, date := range p.Dates() {
		r.Days = append(r.Days, *days[date])
	}
	r.rank(costs)
	return r
}

func add[K ~string](rows map[K]Row, key K, u store.TaskUsage, count int) {
	row := rows[key]
	row.Add(u)
	row.Count += count
	rows[key] = row
}

// spendings splits what a task and its parts spent into the turns that spent it. What became of
// the task became of its parts as well.
func spendings(t *Task, outcome Outcome) []spending {
	all := ownSpendings(t, outcome)
	for i := range t.Parts {
		all = append(all, ownSpendings(&t.Parts[i], outcome)...)
	}
	return all
}

// ownSpendings is spendings without the parts. What the totals of the task hold beyond the
// records of its turns, of which some can be missing, is dated to when the task began.
func ownSpendings(t *Task, outcome Outcome) []spending {
	var out []spending
	recorded := map[store.SandboxActivity]store.TaskUsage{}
	var sum store.TaskUsage
	record := func(at time.Time, activity store.SandboxActivity, u store.TaskUsage) {
		if u == (store.TaskUsage{}) {
			return
		}
		out = append(out, spending{at, activity, outcome, u})
		r := recorded[activity]
		r.Add(u)
		recorded[activity] = r
		sum.Add(u)
	}
	for _, turn := range t.Turns {
		record(turn.Timestamp, turn.SubAgent, turn.Usage())
	}
	began := t.CreatedAt
	if t.StartedAt != nil {
		began = *t.StartedAt
	}
	for _, activity := range slices.Sorted(maps.Keys(t.UsageBreakdown)) {
		record(began, activity, beyond(t.UsageBreakdown[activity], recorded[activity]))
	}
	record(began, Unattributed, beyond(t.Usage, sum))
	return out
}

// beyond returns how much more a holds than b.
func beyond(a, b store.TaskUsage) store.TaskUsage {
	rest := store.TaskUsage{
		InputTokens:          max(0, a.InputTokens-b.InputTokens),
		OutputTokens:         max(0, a.OutputTokens-b.OutputTokens),
		CacheReadInputTokens: max(0, a.CacheReadInputTokens-b.CacheReadInputTokens),
		CacheCreationTokens:  max(0, a.CacheCreationTokens-b.CacheCreationTokens),
		CostUSD:              a.CostUSD - b.CostUSD,
	}
	if rest.CostUSD < 1e-9 { // what adding in another order leaves
		rest.CostUSD = 0
	}
	return rest
}

func folderOf(t *store.Task, folders []string) string {
	for _, folder := range folders {
		if _, ok := t.WorktreePaths[folder]; ok {
			return folder
		}
	}
	if len(t.WorktreePaths) == 0 {
		return Unattributed
	}
	return slices.Min(slices.Collect(maps.Keys(t.WorktreePaths)))
}

// lastFailure returns why a task failed, also after it was tried again.
func lastFailure(t *store.Task) store.FailureCategory {
	if t.FailureCategory != "" || len(t.RetryHistory) == 0 {
		return t.FailureCategory
	}
	return t.RetryHistory[len(t.RetryHistory)-1].FailureCategory
}
