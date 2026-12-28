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

	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/pkg/wholefile"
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
	Months map[string][]Spending `json:"months"`
}

func readLedger(path string) (ledger, error) {
	var l ledger
	text, err := wholefile.Read(path)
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
func (l ledger) in(org, month string) Spending {
	for _, e := range l.Months[org] {
		if e.Month == month {
			return e
		}
	}
	return Spending{Month: month}
}

// with returns the ledger with another entry for a month, and without those that are too old.
func (l ledger) with(org string, changed Spending, now time.Time) ledger {
	next := ledger{Name: l.Name, Months: map[string][]Spending{}}
	if next.Name == "" {
		next.Name = uuid.NewString()
	}
	for id, months := range l.Months {
		next.Months[id] = slices.DeleteFunc(slices.Clone(months), func(e Spending) bool {
			return e.Month < oldestMonth(now) || id == org && e.Month == changed.Month
		})
	}
	next.Months[org] = append(next.Months[org], changed)
	return next
}

// Spend books what an agent has used for work in these folders, when the rules are about it
// and an owner may know. An agent that does not say what its work costs has a cost of 0.
func (b *Book) Spend(usd float64, tokens int64, folders ...string) error {
	given := b.From(folders...)
	if given.ID == "" || given.Rules.SpendingHidden || usd == 0 && tokens == 0 {
		return nil
	}
	used := Spending{USD: usd, Tokens: tokens}
	if usd == 0 {
		used.Unpriced = tokens
	}
	now := time.Now()
	b.mu.Lock()
	defer b.mu.Unlock()
	month := b.ledger.in(given.ID, Month(now))
	month.Add(used)
	next := b.ledger.with(given.ID, month, now)
	if err := wholefile.WriteJSON(b.spent, next, 0o600); err != nil {
		return fmt.Errorf("keep what was spent under the rules of the organization: %w", err)
	}
	b.ledger = next
	return nil
}

// Report returns what this computer says when it asks a server for the rules, by the ID that
// it has there. What was spent under them is in it unless that is not to be said.
func (b *Book) Report(computer, version string) Report {
	given := b.Given(computer)
	says := Report{Number: given.Number, Version: version}
	if given.ID == "" || given.Rules.SpendingHidden {
		return says
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, month := range b.ledger.Months[given.ID] {
		if month.Tokens > 0 || month.USD > 0 {
			says.Ledger, says.Spent = b.ledger.Name, append(says.Spent, month)
		}
	}
	return says
}
