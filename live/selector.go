package live

import (
	"fmt"

	"github.com/qlustra/sail/internal/chart/traversal"
)

// Selector filters populated Legend tokens by their stored pointer type T,
// optionally by Lane, predicate, and boolean conditions, for live Explore walks.
type Selector[T any] struct {
	predicate func(T) bool
	laneID    string
	conds     []Condition
	err       error
}

// Select narrows the actual stored Legend token pointer to T, optionally by at
// most one non-nil predicate. T may be a pointer or an interface implemented by
// that pointer; Sail does not copy the token to match a non-pointer struct type.
func Select[T any](predicates ...func(T) bool) Selector[T] {
	switch len(predicates) {
	case 0:
		return Selector[T]{}
	case 1:
		if predicates[0] != nil {
			return Selector[T]{predicate: predicates[0]}
		}
	}
	return Selector[T]{err: fmt.Errorf("Select requires at most one non-nil predicate")}
}

// AnySpot selects any populated Legend token without narrowing its marker type.
func AnySpot() Selector[any] {
	return Selector[any]{}
}

// InLane restricts eligibility to tokens in the named Lane before predicates or
// conditions run, without pruning descent.
func (s Selector[T]) InLane(id string) Selector[T] {
	if id == "" && s.err == nil {
		s.err = fmt.Errorf("InLane requires a nonempty Lane ID")
	}
	s.laneID = id
	return s
}

// Where attaches one or more boolean conditions (combined with implicit And).
// Calling Where with no conditions or an invalid condition records an error
// reported by Explore.
func (s Selector[T]) Where(conds ...Condition) Selector[T] {
	if len(conds) == 0 {
		if s.err == nil {
			s.err = fmt.Errorf("Where requires at least one condition")
		}
		return s
	}
	next := make([]Condition, len(s.conds), len(s.conds)+len(conds))
	copy(next, s.conds)
	for i, cond := range conds {
		if err := validateCondition(cond); err != nil {
			if s.err == nil {
				s.err = fmt.Errorf("Where condition %d: %w", i+1, err)
			}
			return s
		}
		next = append(next, cond)
	}
	s.conds = next
	return s
}

// Field narrows the resolved live Chart field pointer (field.Address()) to C,
// optionally by at most one non-nil predicate. C may be a pointer or an
// interface implemented by that pointer; a non-pointer struct type will not match.
func (s Selector[T]) Field[C any](predicates ...func(C) bool) FieldSelector[T, C] {
	var conds []Condition
	if len(s.conds) > 0 {
		conds = append([]Condition(nil), s.conds...)
	}
	marker := Selector[T]{
		predicate: s.predicate,
		laneID:    s.laneID,
		conds:     conds,
		err:       s.err,
	}
	switch len(predicates) {
	case 0:
		return FieldSelector[T, C]{marker: marker}
	case 1:
		if predicates[0] != nil {
			return FieldSelector[T, C]{marker: marker, fieldPred: predicates[0]}
		}
	}
	return FieldSelector[T, C]{
		marker: marker,
		err:    fmt.Errorf("Field requires at most one non-nil predicate"),
	}
}

func (s Selector[T]) matchMarker(c *traversal.LiveCandidate) (T, bool) {
	token, ok := c.Marker().(T)
	if !ok {
		var zero T
		return zero, false
	}
	if s.laneID != "" && c.LaneID() != s.laneID {
		var zero T
		return zero, false
	}
	if s.predicate != nil && !s.predicate(token) {
		var zero T
		return zero, false
	}
	return token, true
}

// Encounter registers a callback run on matching tokens with the resolved
// live Encounter. Returning a non-nil error stops Explore immediately.
func (s Selector[T]) Encounter[P any](reduce func(Encounter, P, T) (P, error)) Rule[P] {
	if s.err != nil {
		return Rule[P]{ruleCore: traversal.NewLiveRule[P](nil, s.err)}
	}
	if reduce == nil {
		return Rule[P]{ruleCore: traversal.NewLiveRule[P](nil, fmt.Errorf("missing encounter callback"))}
	}
	conds := append([]Condition(nil), s.conds...)
	sel := Selector[T]{predicate: s.predicate, laneID: s.laneID}
	return Rule[P]{
		ruleCore: traversal.NewLiveRule(func(c *traversal.LiveCandidate, inherited P) (bool, P, error) {
			token, ok := sel.matchMarker(c)
			if !ok {
				return false, inherited, nil
			}
			matched, err := evalConditions(conds, c)
			if err != nil {
				return false, inherited, err
			}
			if !matched {
				return false, inherited, nil
			}
			field, _, err := c.Resolve()
			if err != nil {
				return false, inherited, err
			}
			at := Encounter{
				depth:    c.Depth(),
				lane:     c.Lane(),
				location: c.Location(),
				field:    field,
			}
			next, err := reduce(at, inherited, token)
			return true, next, err
		}, nil),
	}
}

// FieldSelector narrows both the Legend token pointer to T and the resolved
// live Chart field pointer to C.
type FieldSelector[T, C any] struct {
	marker    Selector[T]
	fieldPred func(C) bool
	postConds []Condition
	err       error
}

// Where attaches one or more boolean conditions evaluated after Field narrowing
// (combined with implicit And).
func (f FieldSelector[T, C]) Where(conds ...Condition) FieldSelector[T, C] {
	if len(conds) == 0 {
		if f.err == nil {
			f.err = fmt.Errorf("Where requires at least one condition")
		}
		return f
	}
	next := make([]Condition, len(f.postConds), len(f.postConds)+len(conds))
	copy(next, f.postConds)
	for i, cond := range conds {
		if err := validateCondition(cond); err != nil {
			if f.err == nil {
				f.err = fmt.Errorf("Where condition %d: %w", i+1, err)
			}
			return f
		}
		next = append(next, cond)
	}
	f.postConds = next
	return f
}

// Encounter registers a callback run on matching tokens with both the narrowed
// Legend marker T and narrowed live Chart field C. Returning a non-nil error
// stops Explore immediately.
func (f FieldSelector[T, C]) Encounter[P any](reduce func(Encounter, P, T, C) (P, error)) Rule[P] {
	if f.marker.err != nil {
		return Rule[P]{ruleCore: traversal.NewLiveRule[P](nil, f.marker.err)}
	}
	if f.err != nil {
		return Rule[P]{ruleCore: traversal.NewLiveRule[P](nil, f.err)}
	}
	if reduce == nil {
		return Rule[P]{ruleCore: traversal.NewLiveRule[P](nil, fmt.Errorf("missing encounter callback"))}
	}
	preConds := append([]Condition(nil), f.marker.conds...)
	postConds := append([]Condition(nil), f.postConds...)
	sel := Selector[T]{predicate: f.marker.predicate, laneID: f.marker.laneID}
	fieldPred := f.fieldPred
	return Rule[P]{
		ruleCore: traversal.NewLiveRule(func(c *traversal.LiveCandidate, inherited P) (bool, P, error) {
			token, ok := sel.matchMarker(c)
			if !ok {
				return false, inherited, nil
			}
			matched, err := evalConditions(preConds, c)
			if err != nil {
				return false, inherited, err
			}
			if !matched {
				return false, inherited, nil
			}
			field, addr, err := c.Resolve()
			if err != nil {
				return false, inherited, err
			}
			typedField, ok := addr.(C)
			if !ok {
				return false, inherited, nil
			}
			if fieldPred != nil && !fieldPred(typedField) {
				return false, inherited, nil
			}
			matched, err = evalConditions(postConds, c)
			if err != nil {
				return false, inherited, err
			}
			if !matched {
				return false, inherited, nil
			}
			at := Encounter{
				depth:    c.Depth(),
				lane:     c.Lane(),
				location: c.Location(),
				field:    field,
			}
			next, err := reduce(at, inherited, token, typedField)
			return true, next, err
		}, nil),
	}
}
