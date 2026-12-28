package live

import (
	"testing"

	"github.com/qlustra/sail/internal/chart/traversal"
)

func TestConditionErrorPropagation(t *testing.T) {
	// A LiveCandidate with a nil ChartLocation fails Resolve(), simulating a
	// resolution error inside FieldIs.
	badCand := &traversal.LiveCandidate{}

	cases := []struct {
		name string
		cond Condition
	}{
		{"FieldIs", FieldIs[*int]()},
		{"Not(FieldIs)", Not(FieldIs[*int]())},
		{"And(MarkerIs, FieldIs)", And(MarkerIs[any](), FieldIs[*int]())},
		{"Or(FieldIs, MarkerIs)", Or(FieldIs[*int](), MarkerIs[any]())},
	}

	// MarkerIs[any]() returns false for nil marker; use a candidate with a
	// non-nil marker so And/Or actually reach FieldIs.
	// Construct via traversal.LiveCandidate through Resolve on badCand directly,
	// and test Not/Or/And with a matching non-resolving condition.
	alwaysTrue := Condition{eval: func(*traversal.LiveCandidate) (bool, error) { return true, nil }}
	alwaysFalse := Condition{eval: func(*traversal.LiveCandidate) (bool, error) { return false, nil }}

	cases = []struct {
		name string
		cond Condition
	}{
		{"FieldIs", FieldIs[*int]()},
		{"Not(FieldIs)", Not(FieldIs[*int]())},
		{"And(true, FieldIs)", And(alwaysTrue, FieldIs[*int]())},
		{"Or(false, FieldIs)", Or(alwaysFalse, FieldIs[*int]())},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			matched, err := tc.cond.eval(badCand)
			if err == nil {
				t.Fatalf("expected resolution error to propagate, got matched=%v err=nil", matched)
			}
			if matched {
				t.Fatalf("expected matched=false on error, got true")
			}
		})
	}

	t.Run("short-circuit skips resolution", func(t *testing.T) {
		if matched, err := And(alwaysFalse, FieldIs[*int]()).eval(badCand); err != nil || matched {
			t.Fatalf("And(false, FieldIs) = (%v, %v), want (false, nil)", matched, err)
		}
		if matched, err := Or(alwaysTrue, FieldIs[*int]()).eval(badCand); err != nil || !matched {
			t.Fatalf("Or(true, FieldIs) = (%v, %v), want (true, nil)", matched, err)
		}
	})
}
