// Package live provides typed live Chart access over populated Sail models:
// selectors, boolean conditions, rules, and encounters for whole-tree
// exploration via (*sail.Navigator[L]).Explore, and [ResolveField] and
// [ResolveValue] for resolving an individual populated [Occurrence] against a
// live Chart.
//
// Selectors in this package are strictly for Explore and stay separate from
// sail.Select, which operates only on populated Legend tokens in Survey,
// Course, and Next.
package live
