// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package rules

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"os"
	"slices"
	"time"

	"github.com/google/uuid"

	"latere.ai/x/pkg/atomicfile"

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
)

// Spending is what the agents of a member have used in a month under the rules.
//
//ts:export
type Spending struct {
	Month  string  `json:"month"` // of UTC, as in 2026-12
	USD    float64 `json:"usd"`   // as far as the agents say it
	Tokens int64   `json:"tokens"`
	// Unpriced are those of the tokens whose agents have not said what they cost.
	Unpriced int64 `json:"unpriced"`
}

// Add counts what was used in the same month as well.
func (s *Spending) Add(other Spending) {
	s.USD, s.Tokens, s.Unpriced = s.USD+other.USD, s.Tokens+other.Tokens, s.Unpriced+other.Unpriced
}

// KeptMonths is how many months are kept: this one, and the twelve before.
const KeptMonths = 13

// Month returns the month in which something was used. It is that of UTC, so that all
// computers of a person count the same one.
func Month(at time.Time) string { return at.UTC().Format("2006-01") }

// oldestMonth returns the first month that is kept.
func oldestMonth(now time.Time) string {
	now = now.UTC()
	return Month(time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1-KeptMonths, 0))
}

// IsKept reports whether an amount can be true, and is of a month that is kept. The clock of
// another computer may be ahead of this one.
func (s Spending) IsKept(now time.Time) bool {
	_, err := time.Parse("2006-01", s.Month)
	return err == nil && s.Month >= oldestMonth(now) && s.Month <= Month(now.AddDate(0, 0, 1)) &&
		s.USD >= 0 && !math.IsInf(s.USD, 0) && s.Unpriced >= 0 && s.Tokens >= s.Unpriced
}

// ledger is what the agents on this computer have used under the rules of each organization.
// The tasks cannot say that, because what they have used stays used when one is deleted.
type ledger struct {
	// Name is its own. It stays when the computer joins its server anew, which can tell
	// from it that this was counted before.
	Name string `json:"name"`
	// Months are those of an organization by its ID.
	Months map[string][]entry `json:"months"`
}

type entry struct {
	Spending
	// Unsaid is what was used while the organization had it that nobody is told. It counts
	// for the limit, and is not told later either.
	Unsaid float64 `json:"unsaid,omitzero"`
}

func readLedger(path string) (ledger, error) {
	var l ledger
	text, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return l, nil
	}
	if err == nil {
		err = json.Unmarshal(text, &l, jsonopt.Read)
	}
	if err != nil {
		return ledger{}, fmt.Errorf("read what was spent under the rules of the organization: %w", err)
	}
	return l, nil
}

// in returns what was used under the rules of an organization in a month.
func (l ledger) in(org, month string) entry {
	for _, e := range l.Months[org] {
		if e.Month == month {
			return e
		}
	}
	return entry{Spending: Spending{Month: month}}
}

// with returns the ledger with another entry for a month, and without those that are too old.
func (l ledger) with(org string, changed entry, now time.Time) ledger {
	next := ledger{Name: l.Name, Months: map[string][]entry{}}
	if next.Name == "" {
		next.Name = uuid.NewString()
	}
	for id, months := range l.Months {
		next.Months[id] = slices.DeleteFunc(slices.Clone(months), func(e entry) bool {
			return e.Month < oldestMonth(now) || id == org && e.Month == changed.Month
		})
	}
	next.Months[org] = append(next.Months[org], changed)
	return next
}

// Spend books what an agent has used for work in these folders, when the rules are about it.
// An agent that does not say what its work costs has a cost of 0.
func (b *Book) Spend(usd float64, tokens int64, folders ...string) error {
	given, under := b.Given(), b.Of(folders...)
	if given.ID == "" || len(under.Repositories) == 0 || usd == 0 && tokens == 0 {
		return nil
	}
	now := time.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.ledger.in(given.ID, Month(now))
	if under.SpendingHidden {
		e.Unsaid += usd
	} else {
		used := Spending{USD: usd, Tokens: tokens}
		if usd == 0 {
			used.Unpriced = tokens
		}
		e.Add(used)
	}
	next := b.ledger.with(given.ID, e, now)
	if err := atomicfile.WriteJSON(b.spent, next, 0o600); err != nil {
		return fmt.Errorf("keep what was spent under the rules of the organization: %w", err)
	}
	b.ledger = next
	return nil
}

// Spent returns what the person has spent this month under the rules, on this computer and,
// as far as the server says it, on their others.
func (b *Book) Spent() float64 {
	given, month := b.Given(), Month(time.Now())
	if given.ID == "" {
		return 0
	}
	b.mu.Lock()
	here := b.ledger.in(given.ID, month)
	b.mu.Unlock()
	spent := here.USD + here.Unsaid
	if given.Elsewhere.Month == month {
		spent += given.Elsewhere.USD
	}
	return spent
}

// MonthIsSpent reports whether the person has spent what the rules under which some work is
// done allow for a month.
func (b *Book) MonthIsSpent(under Rules) bool {
	return under.MonthCost > 0 && b.Spent() >= under.MonthCost
}

// Report returns what this computer says when it asks for the rules. What was spent is in it
// unless that is not to be said.
func (b *Book) Report(version string) Report {
	given := b.Given()
	says := Report{Number: given.Number, Version: version}
	if given.ID == "" || given.Rules.SpendingHidden {
		return says
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, e := range b.ledger.Months[given.ID] {
		if e.Tokens > 0 || e.USD > 0 {
			says.Ledger, says.Spent = b.ledger.Name, append(says.Spent, e.Spending)
		}
	}
	return says
}
