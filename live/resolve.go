package live

import (
	"fmt"

	"github.com/qlustra/sail/internal/chart/values"
)

type occurrenceWitness = values.OccurrenceWitness

// Occurrence is a Region or Landmark marker capable of identifying a live Chart
// field. Only types embedding [github.com/qlustra/sail/legend.Region] or
// [github.com/qlustra/sail/legend.Landmark] satisfy Occurrence.
type Occurrence interface {
	occurrenceWitness
}

// ResolveField resolves marker's corresponding field in a live Chart instance
// and narrows its addressable slot pointer (field.Address()) to C.
//
// C may be a concrete pointer type or an interface implemented by that pointer;
// a non-pointer struct type will not match. Returning (zero, false, nil) means
// the live field resolved cleanly but does not satisfy C. Returning a non-nil
// error reports a nil, invalid, or unpopulated marker, a nil or mismatched
// Chart, or a field resolution or addressing failure.
//
// ResolveField does not retain chart and does not construct or copy values.
func ResolveField[C any](marker Occurrence, chart any) (C, bool, error) {
	var zero C
	location, ok := values.StoredLocation(marker)
	if !ok {
		return zero, false, fmt.Errorf("resolve field: missing occurrence marker")
	}
	if location == nil {
		return zero, false, fmt.Errorf("resolve field: no Chart location was recorded")
	}
	field, check := location.Resolve(chart)
	if !check.OK() {
		return zero, false, fmt.Errorf("resolve Chart field: %s", check.Why())
	}
	addr, check := field.Address()
	if !check.OK() {
		return zero, false, fmt.Errorf("address Chart field: %s", check.Why())
	}
	bound, ok := addr.(C)
	if !ok {
		return zero, false, nil
	}
	return bound, true, nil
}
