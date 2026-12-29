// SPDX-FileCopyrightText: 2026 Changkun Ou
// SPDX-License-Identifier: MIT

package awake

import (
	"errors"
	"testing"
)

type fakeHold struct{ ended chan struct{} }

func (h fakeHold) Ended() <-chan struct{} { return h.ended }
func (h fakeHold) Release()               { close(h.ended) }

func TestKeeper(t *testing.T) {
	t.Parallel()
	var holds []fakeHold
	k := NewKeeper(func() (Hold, error) {
		holds = append(holds, fakeHold{make(chan struct{})})
		return holds[len(holds)-1], nil
	})
	keep := func(on bool) {
		t.Helper()
		if err := k.Keep(on); err != nil || k.Awake() != on {
			t.Fatalf("Keep(%v): awake %v, %v", on, k.Awake(), err)
		}
	}
	keep(false)
	keep(true)
	keep(true)
	if len(holds) != 1 {
		t.Fatalf("%d holds for one wish", len(holds))
	}
	keep(false)

	keep(true)
	holds[1].Release() // by somebody else
	if k.Awake() {
		t.Error("the computer is called awake after what kept it so has ended")
	}
	keep(true)
	if len(holds) != 3 {
		t.Errorf("%d holds, want a third after the second has ended", len(holds))
	}
	keep(false)
}

func TestKeeper_WhereNothingCan(t *testing.T) {
	t.Parallel()
	refused := errors.New("refused")
	for name, tc := range map[string]struct {
		k    *Keeper
		want error
	}{
		"nothing is there": {new(Keeper), ErrNotHere},
		"it is refused":    {NewKeeper(func() (Hold, error) { return nil, refused }), refused},
	} {
		if err := tc.k.Keep(true); !errors.Is(err, tc.want) || tc.k.Awake() {
			t.Errorf("%s: %v, awake %v", name, err, tc.k.Awake())
		}
		if err := tc.k.Keep(false); err != nil {
			t.Errorf("%s, and it is no longer wanted: %v", name, err)
		}
	}
}
