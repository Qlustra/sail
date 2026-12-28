package sail

import (
	"fmt"

	"github.com/qlustra/sail/internal/chart/traversal"
	"github.com/qlustra/sail/live"
)

// Explore visits present tokens depth-first below the populated Legend (the
// depth-zero root) alongside a live Chart instance, in the given sibling order.
//
// Matching top-level rules run in registration order; use live.First to stop at
// the first matching rule in a group. Each child receives its parent's final
// prefix by value: sibling replacements do not leak, referenced storage is
// shared. Matching filters encounters, not descent.
//
// Explore validates chart and all rules (including nested live.First groups)
// before walking, checks chart's root type against the first present token,
// resolves live fields lazily at most once per token, and stops immediately on
// the first error.
func (c *Navigator[L]) Explore[P any](legend *L, chart any, order TraversalOrder, scopeSeed P, rules ...live.Rule[P]) error {
	if c == nil || c.grammar == nil || legend == nil {
		return fmt.Errorf("Explore requires a compiled Navigator and a populated Legend")
	}
	if order != ChartOrder && order != LegendOrder {
		return fmt.Errorf("invalid Explore order %q", order)
	}
	return traversal.Explore(c.grammar, legend, chart, order == ChartOrder, scopeSeed, rules)
}
