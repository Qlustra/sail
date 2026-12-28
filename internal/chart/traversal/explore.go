package traversal

import (
	"fmt"
	"reflect"

	"github.com/qlustra/intel/capture"
	"github.com/qlustra/sail/internal/chart/declarations"
	"github.com/qlustra/sail/internal/chart/values"
)

// LiveCandidate holds one present Legend token and lazily resolves its
// corresponding live Chart field at most once per token.
type LiveCandidate struct {
	depth    int
	lane     *declarations.LaneCarrier
	marker   any
	location *values.ChartLocation
	chart    any

	resolved bool
	field    *capture.ValueInterrogator
	address  any
	resErr   error
}

// Depth counts token steps from the Legend root. Immediate tokens have depth 1.
func (c *LiveCandidate) Depth() int { return c.depth }

// Lane returns the enclosing Lane carrier, or nil if unavailable.
func (c *LiveCandidate) Lane() *declarations.LaneCarrier { return c.lane }

// LaneID returns the enclosing Lane ID, or empty string for an unnamed Lane.
func (c *LiveCandidate) LaneID() string {
	if c.lane == nil {
		return ""
	}
	return c.lane.ID
}

// Marker returns the stored pointer to the populated Legend token.
func (c *LiveCandidate) Marker() any { return c.marker }

// Location returns an independent snapshot of the token's recorded ChartLocation.
func (c *LiveCandidate) Location() *values.ChartLocation {
	return values.CloneLocation(c.location)
}

// Resolve resolves the token's live Chart field and its addressable pointer at
// most once per token, caching both success and failure for subsequent rules.
func (c *LiveCandidate) Resolve() (*capture.ValueInterrogator, any, error) {
	if c.resolved {
		return c.field, c.address, c.resErr
	}
	c.resolved = true
	field, check := c.location.Resolve(c.chart)
	if !check.OK() {
		c.resErr = fmt.Errorf("resolve Chart field: %s", check.Why())
		return nil, nil, c.resErr
	}
	addr, check := field.Address()
	if !check.OK() {
		c.resErr = fmt.Errorf("address Chart field: %s", check.Why())
		return nil, nil, c.resErr
	}
	c.field = field
	c.address = addr
	return c.field, c.address, nil
}

// LiveRule is the internal execution contract implemented by live.Rule[P].
type LiveRule[P any] interface {
	liveRuleErr() error
	applyLive(*LiveCandidate, P) (bool, P, error)
}

// LiveRuleCore is embedded by live.Rule[P] to satisfy LiveRule[P] without
// exposing internal methods on live.Rule[P]'s public API.
type LiveRuleCore[P any] struct {
	apply func(*LiveCandidate, P) (bool, P, error)
	err   error
}

// NewLiveRule constructs a LiveRuleCore with either an executable apply
// function or a deferred configuration error.
func NewLiveRule[P any](apply func(*LiveCandidate, P) (bool, P, error), err error) LiveRuleCore[P] {
	return LiveRuleCore[P]{apply: apply, err: err}
}

func (r LiveRuleCore[P]) liveRuleErr() error {
	if r.err != nil {
		return r.err
	}
	if r.apply == nil {
		return fmt.Errorf("missing encounter callback")
	}
	return nil
}

func (r LiveRuleCore[P]) applyLive(c *LiveCandidate, inherited P) (bool, P, error) {
	return r.apply(c, inherited)
}

// ValidateLiveRule checks a LiveRule's preflight configuration.
func ValidateLiveRule[P any, R LiveRule[P]](rule R) error {
	return rule.liveRuleErr()
}

// ApplyLiveRule evaluates a validated LiveRule against a LiveCandidate.
func ApplyLiveRule[P any, R LiveRule[P]](rule R, c *LiveCandidate, inherited P) (bool, P, error) {
	return rule.applyLive(c, inherited)
}

// Explore visits the tokens of a populated Legend in depth-first order alongside
// a live Chart instance, running all top-level rules in registration order and
// stopping immediately on the first error.
func Explore[L, P any, R LiveRule[P]](
	grammar *declarations.Legend,
	legend *L,
	chart any,
	chartOrder bool,
	scopeSeed P,
	rules []R,
) error {
	if grammar == nil {
		return fmt.Errorf("explore requires a compiled grammar")
	}
	if legend == nil {
		return fmt.Errorf("explore requires a non-nil pointer to the populated Legend")
	}
	chartVal := reflect.ValueOf(chart)
	if !chartVal.IsValid() || chartVal.Kind() != reflect.Pointer || chartVal.IsNil() || chartVal.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("explore requires a non-nil pointer to a live Chart struct")
	}
	for i, rule := range rules {
		if err := rule.liveRuleErr(); err != nil {
			return fmt.Errorf("rule %d: %w", i+1, err)
		}
	}
	potentialLegendMarker, check := capture.Value(legend)
	if !check.OK() {
		return fmt.Errorf("explore Legend: %s", check.Why())
	}
	legendMarker, check := potentialLegendMarker.AsStruct()
	if !check.OK() {
		return fmt.Errorf("explore Legend: %s", check.Why())
	}

	state := &exploreState[P, R]{
		chart:         chart,
		chartElemType: chartVal.Type().Elem(),
		chartOrder:    chartOrder,
		rules:         rules,
	}
	return state.walkScope(legendMarker, grammar.Lanes, 1, scopeSeed)
}

type exploreState[P any, R LiveRule[P]] struct {
	chart         any
	chartElemType reflect.Type
	chartOrder    bool
	rules         []R
	rootChecked   bool
}

func (s *exploreState[P, R]) walkScope(
	marker *capture.StructValueInterrogator,
	lanes []*declarations.LaneCarrier,
	depth int,
	inheritedScope P,
) error {
	spotTokens, err := getBodySpotTokens(marker, lanes, s.chartOrder)
	if err != nil {
		return err
	}
	for _, tok := range spotTokens {
		if !s.rootChecked {
			expected := tok.location.ChartType()
			if expected == nil || expected.CapturedType() == nil {
				return fmt.Errorf("explore Chart: recorded Chart location has no root type")
			}
			if expected.CapturedType() != s.chartElemType {
				return fmt.Errorf("explore Chart: root type %v does not match recorded Chart type %v", s.chartElemType, expected.CapturedType())
			}
			s.rootChecked = true
		}

		cand := &LiveCandidate{
			depth:    depth,
			lane:     tok.lane,
			marker:   tok.markerPointer,
			location: tok.location,
			chart:    s.chart,
		}
		prefix := inheritedScope
		for _, rule := range s.rules {
			_, next, err := rule.applyLive(cand, prefix)
			if err != nil {
				return err
			}
			prefix = next
		}
		if tok.spot.For == declarations.SpotForRegion {
			region, check := tok.markerValue.AsStruct()
			if !check.OK() {
				return fmt.Errorf("Region destination: %s", check.Why())
			}
			if err := s.walkScope(region, tok.spot.Region.Declaration.Lanes, depth+1, prefix); err != nil {
				return err
			}
		}
	}
	return nil
}
