// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package adversarial

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	toposadv "latere.ai/x/topos/adversarial"

	"latere.ai/x/wallfacer/internal/hooks"
	"latere.ai/x/wallfacer/internal/pkg/jsonopt"
	"latere.ai/x/wallfacer/internal/review"
)

// stopped has why the engine ends a debate before the reviewers are done. For any other reason
// they had nothing more to say, or the rounds were over.
var stopped = map[string]reason{"cost-cap": noTokens, "malformed-output": noForm}

// attack is a fault as the engine writes it down.
type attack struct {
	ID        string `json:"attack_id"`
	Critic    int    `json:"critic_index"`
	Location  string `json:"location"`
	Claim     string `json:"claim"`
	Expected  string `json:"expected_violation"`
	Reproduce string `json:"reproduction"`
	Status    string `json:"status"`
	Body      string `json:"body_path"` // of the texts, when they are long
}

// verdict returns what the reviewers have come to, each with the faults that it has named.
func (d *debate) verdict(sum *toposadv.Summary) (review.Verdict, error) {
	attacks, err := attacksIn(sum.SessionDir)
	if err != nil {
		return review.Verdict{}, err
	}
	answers := answersTo(d.answers)
	v := review.Verdict{Outcome: hooks.Passed}
	why, early := stopped[sum.Termination]
	for seat, model := range d.models {
		vote := review.Vote{Model: model, Outcome: hooks.Passed}
		for _, a := range attacks {
			if a.Critic != seat+1 {
				continue
			}
			named := a.fault(answers[a.ID])
			vote.Faults = append(vote.Faults, named)
			if named.Stands() {
				vote.Outcome = hooks.Failed
			}
		}
		if early && seat+1 >= len(sum.Forks) && vote.Outcome == hooks.Passed {
			vote.Outcome, vote.Says = hooks.Impossible, why.Error()
		}
		v.Votes = append(v.Votes, vote)
	}
	for _, how := range []hooks.Outcome{hooks.Impossible, hooks.Failed} { // a fault says more than silence
		if slices.ContainsFunc(v.Votes, func(vote review.Vote) bool { return vote.Outcome == how }) {
			v.Outcome = how
		}
	}
	return v, nil
}

// attacksIn returns the faults of a session as they were at its end, in their order.
func attacksIn(session string) ([]attack, error) {
	content, err := os.ReadFile(ledger(session))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil // nobody has named one
	}
	if err != nil {
		return nil, fmt.Errorf("read what the debate has found: %w", err)
	}
	var all []attack
	lines := bufio.NewScanner(bytes.NewReader(content))
	lines.Buffer(nil, len(content)+1)
	for lines.Scan() {
		var now attack
		if err := json.Unmarshal(lines.Bytes(), &now, jsonopt.Read); err != nil {
			return nil, fmt.Errorf("read what the debate has found: %w", err)
		}
		if now.Body != "" {
			if err := now.readBody(session); err != nil {
				return nil, err
			}
		}
		at := slices.IndexFunc(all, func(a attack) bool { return a.ID == now.ID })
		if at < 0 {
			all = append(all, now)
			continue
		}
		was := &all[at]
		was.Location, was.Status = cmp.Or(now.Location, was.Location), cmp.Or(now.Status, was.Status)
		was.Claim, was.Expected, was.Reproduce = cmp.Or(now.Claim, was.Claim), cmp.Or(now.Expected, was.Expected), cmp.Or(now.Reproduce, was.Reproduce)
	}
	return all, lines.Err()
}

func (a *attack) readBody(session string) error {
	content, err := os.ReadFile(filepath.Join(session, filepath.FromSlash(a.Body)))
	if err == nil {
		err = json.Unmarshal(content, a, jsonopt.Read)
	}
	if err != nil {
		return fmt.Errorf("read a long fault of the debate: %w", err)
	}
	return nil
}

// place is where a fault is, as the engine has reviewers write it.
var place = regexp.MustCompile(`^(.+?):(\d+)`)

func (a attack) fault(answer reply) review.Fault {
	f := review.Fault{Says: review.Sentence(a.Claim), File: review.File(a.Location), Answer: answer.says}
	if m := place.FindStringSubmatch(a.Location); m != nil {
		f.File = review.File(m[1])
		f.Line, _ = strconv.Atoi(m[2]) // it has digits only, and one that is too long is no line
	}
	if a.Expected != "" {
		f.Shown = "Seen by: " + strings.TrimSpace(a.Expected)
	}
	if a.Reproduce != "" {
		f.Shown = strings.TrimSpace(f.Shown + "\nTo reproduce:\n" + strings.TrimSpace(a.Reproduce))
	}
	switch {
	case a.Status == "withdrawn":
		f.State = review.Withdrawn
	case answer.agrees:
		f.State = review.Agreed
	case answer.says != "":
		f.State = review.Disputed
	}
	return f
}

// reply is what the author has said to a fault.
type reply struct {
	agrees bool
	says   string
}

// point is the beginning of an answer to one fault, see [answerForm].
var point = regexp.MustCompile(`(?im)^[^\w\n]*(rebut|agree|concede|push-back)\s+(c\d+-\d+)\b[^\w\n]*`)

// answersTo returns the last answer to each fault by its name.
func answersTo(answers []string) map[string]reply {
	to := map[string]reply{}
	for _, text := range answers {
		all := point.FindAllStringSubmatchIndex(text, -1)
		for n, m := range all {
			end := len(text)
			if n+1 < len(all) {
				end = all[n+1][0]
			}
			verb := strings.ToLower(text[m[2]:m[3]])
			to[text[m[4]:m[5]]] = reply{agrees: verb == "agree" || verb == "concede", says: review.Sentence(text[m[1]:end])}
		}
	}
	return to
}
