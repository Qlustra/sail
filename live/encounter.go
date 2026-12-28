package live

import (
	"github.com/qlustra/intel/capture"
	"github.com/qlustra/sail/internal/chart/declarations"
	"github.com/qlustra/sail/internal/chart/values"
)

// Encounter describes an incoming grammatical step together with the resolved
// live Chart field for that occurrence.
type Encounter struct {
	depth    int
	lane     *declarations.LaneCarrier
	location *values.ChartLocation
	field    *capture.ValueInterrogator
}

// Depth counts token steps from the Legend root. Immediate tokens have depth 1.
func (e Encounter) Depth() int { return e.depth }

// LaneID is empty for an unnamed Lane. IDs are local to the enclosing body.
func (e Encounter) LaneID() string {
	if e.lane == nil {
		return ""
	}
	return e.lane.ID
}

// Location returns an independent snapshot of the token's recorded ChartLocation.
func (e Encounter) Location() *values.ChartLocation {
	return values.CloneLocation(e.location)
}

// Field returns Intel's handle to the actual live Chart field.
func (e Encounter) Field() *capture.ValueInterrogator {
	return e.field
}
