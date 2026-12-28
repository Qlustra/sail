package live

import (
	"fmt"

	"github.com/qlustra/sail/internal/chart/traversal"
)

type ruleCore[P any] = traversal.LiveRuleCore[P]

// Rule is a typed Explore encounter registered with Selector.Encounter,
// FieldSelector.Encounter, or grouped with First.
type Rule[P any] struct {
	ruleCore[P]
}

// First groups rules so at most the first matching rule runs for a given token.
// First validates all child rules upfront; an empty rule list or any invalid
// child rule is reported by Explore before traversal begins.
func First[P any](rules ...Rule[P]) Rule[P] {
	if len(rules) == 0 {
		return Rule[P]{ruleCore: traversal.NewLiveRule[P](nil, fmt.Errorf("First requires at least one rule"))}
	}
	copied := make([]Rule[P], len(rules))
	for i, rule := range rules {
		if err := traversal.ValidateLiveRule(rule); err != nil {
			return Rule[P]{ruleCore: traversal.NewLiveRule[P](nil, fmt.Errorf("First rule %d: %w", i+1, err))}
		}
		copied[i] = rule
	}
	return Rule[P]{
		ruleCore: traversal.NewLiveRule(func(c *traversal.LiveCandidate, inherited P) (bool, P, error) {
			for _, rule := range copied {
				matched, next, err := traversal.ApplyLiveRule(rule, c, inherited)
				if err != nil {
					return false, inherited, err
				}
				if matched {
					return true, next, nil
				}
			}
			return false, inherited, nil
		}, nil),
	}
}
