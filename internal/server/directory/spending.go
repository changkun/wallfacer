// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package directory

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"latere.ai/x/wallfacer/internal/rules"
)

// An account is what one ledger of a member says of a month.
type account struct {
	ID       string  `db:"id"`
	Org      string  `db:"org"`
	Person   string  `db:"person"`
	Ledger   string  `db:"ledger"`
	Month    string  `db:"month"`
	USD      float64 `db:"usd"`
	Tokens   int64   `db:"tokens"`
	Unpriced int64   `db:"unpriced"`
}

func (a account) spending() rules.Spending {
	return rules.Spending{Month: a.Month, USD: a.USD, Tokens: a.Tokens, Unpriced: a.Unpriced}
}

// longestLedger is the longest name of a ledger. Wallfacer gives each a UUID.
const longestLedger = 36

// accountsOf returns what a computer says of its person's months, as far as it can be true.
func accountsOf(computer Edge, says rules.Report, now time.Time) []account {
	if says.Ledger == "" || len(says.Ledger) > longestLedger || strings.ToValidUTF8(says.Ledger, "") != says.Ledger || strings.ContainsRune(says.Ledger, 0) {
		return nil
	}
	var all []account
	for _, s := range says.Spent {
		if s.IsKept(now) {
			all = append(all, account{
				ID:  strings.Join([]string{computer.Org.ID, computer.Person.ID, says.Ledger, s.Month}, "/"),
				Org: computer.Org.ID, Person: computer.Person.ID, Ledger: says.Ledger, Month: s.Month,
				USD: s.USD, Tokens: s.Tokens, Unpriced: s.Unpriced,
			})
		}
	}
	return all
}

// Spend keeps what a computer says that its person has spent, in the place of what the same
// ledger has said before. It returns what they have spent this month on their others. Where
// the organization has it that nobody is told, nothing is kept.
func (d *Directory) Spend(ctx context.Context, computer Edge, says rules.Report) (rules.Spending, error) {
	now := now()
	elsewhere, said := rules.Spending{Month: rules.Month(now)}, accountsOf(computer, says, now)
	var have []account
	err := d.view(ctx, func(t tx) (err error) {
		have, err = accounts.Find(ctx, t, "org", computer.Org.ID)
		return err
	})
	if err != nil {
		return elsewhere, err
	}
	for _, a := range have {
		if a.Person == computer.Person.ID && a.Month == elsewhere.Month && a.Ledger != says.Ledger {
			elsewhere.Add(a.spending())
		}
	}
	if !slices.ContainsFunc(said, func(a account) bool { return !slices.Contains(have, a) }) {
		return elsewhere, nil
	}
	return elsewhere, d.change(ctx, func(t tx) error {
		if _, r, err := t.rulesOf(ctx, computer.Org.ID); err != nil || r.SpendingHidden {
			return err
		}
		if _, err := t.membership(ctx, computer.Person.ID, computer.Org.ID); err != nil {
			return err // they have left at the same moment
		}
		for _, a := range said {
			if err := accounts.Put(ctx, t, a); err != nil {
				return err
			}
		}
		return t.removeAccounts(ctx, computer.Org.ID, func(a account) bool { return !a.spending().IsKept(now) })
	})
}

// removeAccounts deletes some of what is known of the spending in an organization.
func (t tx) removeAccounts(ctx context.Context, org string, which func(account) bool) error {
	all, err := accounts.Find(ctx, t, "org", org)
	if err != nil {
		return err
	}
	for _, a := range all {
		if !which(a) {
			continue
		}
		if err := accounts.Remove(ctx, t, "id", a.ID); err != nil {
			return err
		}
	}
	return nil
}

// Spender is a member of an organization with what they have spent there.
type Spender struct {
	Person Person
	Months []rules.Spending // the newest first, and none without anything
}

// Spenders lists the members of whom something is known, by name. An owner sees all of them,
// and any other member only themselves.
func (d *Directory) Spenders(ctx context.Context, by, slug string) (list []Spender, err error) {
	err = d.view(ctx, func(t tx) error {
		list = nil
		place, err := t.enter(ctx, by, slug)
		if err != nil {
			return err
		}
		all, err := accounts.Find(ctx, t, "org", place.ID)
		if err != nil {
			return err
		}
		of := map[string]map[string]rules.Spending{} // by person and month
		for _, a := range all {
			if place.Role != Owner && a.Person != by {
				continue
			}
			if of[a.Person] == nil {
				of[a.Person] = map[string]rules.Spending{}
			}
			month := of[a.Person][a.Month]
			month.Month = a.Month
			month.Add(a.spending())
			of[a.Person][a.Month] = month
		}
		for id, months := range of {
			person, err := people.One(ctx, t, "id", id)
			if err != nil {
				return err
			}
			s := Spender{Person: person}
			for _, month := range months {
				s.Months = append(s.Months, month)
			}
			slices.SortFunc(s.Months, func(a, b rules.Spending) int { return strings.Compare(b.Month, a.Month) })
			list = append(list, s)
		}
		return nil
	})
	slices.SortFunc(list, func(a, b Spender) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Person.Name), strings.ToLower(b.Person.Name)), strings.Compare(a.Person.ID, b.Person.ID))
	})
	return list, err
}
