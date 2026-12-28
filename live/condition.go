package live

import (
	"fmt"

	"github.com/qlustra/sail/internal/chart/traversal"
)

// Condition filters live Explore encounters without changing the callback's
// static parameter types. Conditions compose with And, Or, and Not, and any
// evaluation error propagates immediately rather than being treated as a
// non-match.
type Condition struct {
	eval func(*traversal.LiveCandidate) (bool, error)
	err  error
}

func validateCondition(c Condition) error {
	if c.err != nil {
		return c.err
	}
	if c.eval == nil {
		return fmt.Errorf("missing condition")
	}
	return nil
}

// MarkerIs matches when the populated Legend token pointer satisfies T
// (a concrete pointer type or an interface implemented by that pointer).
// It does not resolve the live Chart field.
func MarkerIs[T any]() Condition {
	return Condition{
		eval: func(c *traversal.LiveCandidate) (bool, error) {
			_, ok := c.Marker().(T)
			return ok, nil
		},
	}
}

// FieldIs matches when the resolved live Chart field pointer (field.Address())
// satisfies C (a concrete pointer type or an interface implemented by that
// pointer). A non-pointer struct type will not match.
func FieldIs[C any]() Condition {
	return Condition{
		eval: func(c *traversal.LiveCandidate) (bool, error) {
			_, addr, err := c.Resolve()
			if err != nil {
				return false, err
			}
			_, ok := addr.(C)
			return ok, nil
		},
	}
}

// InLane matches when the enclosing Lane's ID equals id. It does not resolve
// the live Chart field. An empty id is a configuration error.
func InLane(id string) Condition {
	if id == "" {
		return Condition{err: fmt.Errorf("InLane requires a nonempty Lane ID")}
	}
	return Condition{
		eval: func(c *traversal.LiveCandidate) (bool, error) {
			return c.LaneID() == id, nil
		},
	}
}

// And matches when every condition matches, short-circuiting left-to-right.
// An empty list or invalid child condition is a configuration error.
func And(conds ...Condition) Condition {
	if len(conds) == 0 {
		return Condition{err: fmt.Errorf("And requires at least one condition")}
	}
	copied := make([]Condition, len(conds))
	for i, cond := range conds {
		if err := validateCondition(cond); err != nil {
			return Condition{err: fmt.Errorf("And condition %d: %w", i+1, err)}
		}
		copied[i] = cond
	}
	return Condition{
		eval: func(c *traversal.LiveCandidate) (bool, error) {
			for _, cond := range copied {
				matched, err := cond.eval(c)
				if err != nil {
					return false, err
				}
				if !matched {
					return false, nil
				}
			}
			return true, nil
		},
	}
}

// Or matches when at least one condition matches, short-circuiting left-to-right.
// An empty list or invalid child condition is a configuration error.
func Or(conds ...Condition) Condition {
	if len(conds) == 0 {
		return Condition{err: fmt.Errorf("Or requires at least one condition")}
	}
	copied := make([]Condition, len(conds))
	for i, cond := range conds {
		if err := validateCondition(cond); err != nil {
			return Condition{err: fmt.Errorf("Or condition %d: %w", i+1, err)}
		}
		copied[i] = cond
	}
	return Condition{
		eval: func(c *traversal.LiveCandidate) (bool, error) {
			for _, cond := range copied {
				matched, err := cond.eval(c)
				if err != nil {
					return false, err
				}
				if matched {
					return true, nil
				}
			}
			return false, nil
		},
	}
}

// Not matches when cond does not match. An evaluation error from cond
// propagates immediately and is never flipped into a match.
func Not(cond Condition) Condition {
	if err := validateCondition(cond); err != nil {
		return Condition{err: fmt.Errorf("Not condition: %w", err)}
	}
	return Condition{
		eval: func(c *traversal.LiveCandidate) (bool, error) {
			matched, err := cond.eval(c)
			if err != nil {
				return false, err
			}
			return !matched, nil
		},
	}
}

func evalConditions(conds []Condition, c *traversal.LiveCandidate) (bool, error) {
	for _, cond := range conds {
		matched, err := cond.eval(c)
		if err != nil {
			return false, err
		}
		if !matched {
			return false, nil
		}
	}
	return true, nil
}
