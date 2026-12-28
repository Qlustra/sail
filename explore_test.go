package sail_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
	"github.com/qlustra/sail/live"
)

type exploreLegend struct {
	legend.Legend `sail:"legend" mark:"exp" legend:"explore"`
	Main          exploreMainLane  `sail:"lane" lane:"main"`
	Extra         exploreExtraLane `sail:"lane" lane:"extra"`
}

type exploreMainLane struct {
	legend.Lane
	Leaves []exploreLeaf  `sail:"spot" spot:"multi"`
	Groups []exploreGroup `sail:"spot" spot:"multi"`
}

type exploreExtraLane struct {
	legend.Lane
	Tags []exploreTag `sail:"spot" spot:"multi"`
}

type exploreGroup struct {
	legend.Region `sail:"region" family:"group"`
	Name          legend.Feature  `sail:"feature" symbol:"name"`
	Main          exploreMainLane `sail:"lane" lane:"main"`
}

type exploreLeaf struct {
	legend.Landmark `sail:"landmark" family:"leaf"`
	Name            legend.Feature `sail:"feature" symbol:"name"`
}

type exploreTag struct {
	legend.Landmark `sail:"landmark" family:"tag"`
	Name            legend.Feature `sail:"feature" symbol:"name"`
}

type namedMarker interface {
	MarkerName() string
}

func (g *exploreGroup) MarkerName() string { return g.Name.Get() }
func (l *exploreLeaf) MarkerName() string  { return l.Name.Get() }
func (t *exploreTag) MarkerName() string   { return t.Name.Get() }

type ensurer interface {
	Ensure(tag string)
}

type specialEnsurer interface {
	ensurer
	Special() string
}

type collection interface {
	IsCollection() bool
}

type leafNode struct {
	Log []string
}

func (n *leafNode) Ensure(tag string) { n.Log = append(n.Log, "leaf:"+tag) }

type specialLeafNode struct {
	Log []string
}

func (n *specialLeafNode) Ensure(tag string) { n.Log = append(n.Log, "special:"+tag) }
func (n *specialLeafNode) Special() string   { return "yes" }

type collectionNode struct {
	Log []string
}

func (n *collectionNode) Ensure(tag string)  { n.Log = append(n.Log, "coll:"+tag) }
func (n *collectionNode) IsCollection() bool { return true }

type plainNode struct {
	Value string
}

type exploreChart struct {
	First struct {
		Child specialLeafNode `exp:"leaf" name:"one"`
	} `exp:"group" name:"first"`
	Middle leafNode       `exp:"leaf" name:"middle"`
	Coll   collectionNode `exp:"leaf" name:"coll"`
	Plain  plainNode      `exp:"tag" name:"plain"`
}

type emptyExploreChart struct{}

type wrongExploreChart struct {
	Other string
}

func TestExploreOrderPrefixAndLiveMutation(t *testing.T) {
	nav, err := sail.Compile[exploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[exploreChart]()
	if err != nil {
		t.Fatal(err)
	}

	chartA := &exploreChart{Plain: plainNode{Value: "A"}}
	chartB := &exploreChart{Plain: plainNode{Value: "B"}}

	// Reuse the same populated Legend against two independent live Charts.
	for _, tc := range []struct {
		name  string
		chart *exploreChart
		order sail.TraversalOrder
		want  []string
	}{
		{
			name:  "ChartOrder-A",
			chart: chartA,
			order: sail.ChartOrder,
			want:  []string{"d1/main:first:seed", "d2/main:one:seed/first", "d1/main:middle:seed", "d1/main:coll:seed", "d1/extra:plain:seed"},
		},
		{
			name:  "LegendOrder-B",
			chart: chartB,
			order: sail.LegendOrder,
			want:  []string{"d1/main:middle:seed", "d1/main:coll:seed", "d1/main:first:seed", "d2/main:one:seed/first", "d1/extra:plain:seed"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			err := nav.Explore(model, tc.chart, tc.order, "seed",
				live.Select[*exploreGroup]().Encounter(func(at live.Encounter, prefix string, g *exploreGroup) (string, error) {
					got = append(got, "d"+itoa(at.Depth())+"/"+at.LaneID()+":"+g.Name.Get()+":"+prefix)
					if at.Location() == nil || at.Field() == nil {
						t.Fatal("expected non-nil Location and Field")
					}
					return prefix + "/" + g.Name.Get(), nil
				}),
				live.Select[*exploreLeaf]().Field[ensurer]().Encounter(func(at live.Encounter, prefix string, l *exploreLeaf, target ensurer) (string, error) {
					got = append(got, "d"+itoa(at.Depth())+"/"+at.LaneID()+":"+l.Name.Get()+":"+prefix)
					target.Ensure(prefix)
					return "ignored-by-siblings", nil
				}),
				live.Select[*exploreTag]().Field[*plainNode]().Encounter(func(at live.Encounter, prefix string, tag *exploreTag, target *plainNode) (string, error) {
					got = append(got, "d"+itoa(at.Depth())+"/"+at.LaneID()+":"+tag.Name.Get()+":"+prefix)
					target.Value += ":visited"
					return prefix, nil
				}),
			)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("encounters = %v, want %v", got, tc.want)
			}
		})
	}

	// Verify live mutations landed on each independent chart instance.
	if !reflect.DeepEqual(chartA.First.Child.Log, []string{"special:seed/first"}) {
		t.Fatalf("chartA.First.Child.Log = %v", chartA.First.Child.Log)
	}
	if !reflect.DeepEqual(chartA.Middle.Log, []string{"leaf:seed"}) {
		t.Fatalf("chartA.Middle.Log = %v", chartA.Middle.Log)
	}
	if chartA.Plain.Value != "A:visited" || chartB.Plain.Value != "B:visited" {
		t.Fatalf("plain values = %q, %q", chartA.Plain.Value, chartB.Plain.Value)
	}
}

func TestExploreConditionsFirstAndChaining(t *testing.T) {
	nav, err := sail.Compile[exploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[exploreChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &exploreChart{}

	var log []string
	// Base selector reused with different Where chains to verify no slice aliasing.
	base := live.Select[namedMarker]().InLane("main")

	err = nav.Explore(model, chart, sail.ChartOrder, struct{}{},
		// First-match capability dispatch excluding collections.
		live.First(
			base.Where(live.Not(live.FieldIs[collection]())).
				Field[specialEnsurer]().
				Encounter(func(_ live.Encounter, s struct{}, m namedMarker, target specialEnsurer) (struct{}, error) {
					log = append(log, "special:"+m.MarkerName())
					target.Ensure("first")
					return s, nil
				}),
			base.Where(live.Not(live.FieldIs[collection]())).
				Field[ensurer]().
				Encounter(func(_ live.Encounter, s struct{}, m namedMarker, target ensurer) (struct{}, error) {
					log = append(log, "generic:"+m.MarkerName())
					target.Ensure("first")
					return s, nil
				}),
			live.First(
				base.Field[collection]().
					Where(live.MarkerIs[*exploreLeaf]()).
					Encounter(func(_ live.Encounter, s struct{}, m namedMarker, _ collection) (struct{}, error) {
						log = append(log, "coll:"+m.MarkerName())
						return s, nil
					}),
			),
		),
		// Second orthogonal top-level rule using AnySpot + Or + InLane condition.
		live.AnySpot().
			Where(live.Or(
				live.And(live.InLane("extra"), live.FieldIs[*plainNode]()),
				live.FieldIs[*leafNode](),
			)).
			Encounter(func(_ live.Encounter, s struct{}, tok any) (struct{}, error) {
				if m, ok := tok.(namedMarker); ok {
					log = append(log, "any:"+m.MarkerName())
				}
				return s, nil
			}),
	)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"special:one", "generic:middle", "any:middle", "coll:coll", "any:plain"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %v, want %v", log, want)
	}
}

func TestExploreFailFastStopsImmediately(t *testing.T) {
	nav, err := sail.Compile[exploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[exploreChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &exploreChart{}

	boom := errors.New("stop here")
	var visited []string
	err = nav.Explore(model, chart, sail.ChartOrder, struct{}{},
		live.Select[namedMarker]().Encounter(func(_ live.Encounter, s struct{}, m namedMarker) (struct{}, error) {
			visited = append(visited, m.MarkerName())
			if m.MarkerName() == "first" {
				return s, boom
			}
			return s, nil
		}),
	)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	if !reflect.DeepEqual(visited, []string{"first"}) {
		t.Fatalf("visited = %v, want [first]", visited)
	}
}

func TestExploreNonPointerStructFieldAndBogusTypesMatchNothing(t *testing.T) {
	nav, err := sail.Compile[exploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[exploreChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &exploreChart{}

	hits := 0
	err = nav.Explore(model, chart, sail.ChartOrder, struct{}{},
		// Non-pointer struct type for Field never matches (value-only Chart slot address is *leafNode).
		live.Select[*exploreLeaf]().Field[leafNode]().Encounter(func(_ live.Encounter, s struct{}, _ *exploreLeaf, _ leafNode) (struct{}, error) {
			hits++
			return s, nil
		}),
		// Bogus marker type never matches and does not error.
		live.Select[*wrongExploreChart]().Encounter(func(_ live.Encounter, s struct{}, _ *wrongExploreChart) (struct{}, error) {
			hits++
			return s, nil
		}),
	)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if hits != 0 {
		t.Fatalf("hits = %d, want 0", hits)
	}
}

func TestExplorePreflightAndRootTypeValidation(t *testing.T) {
	nav, err := sail.Compile[exploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[exploreChart]()
	if err != nil {
		t.Fatal(err)
	}
	emptyModel, err := nav.Build[emptyExploreChart]()
	if err != nil {
		t.Fatal(err)
	}

	noop := live.Select[*exploreLeaf]().Encounter(func(_ live.Encounter, s struct{}, _ *exploreLeaf) (struct{}, error) {
		return s, nil
	})
	var nilNav *sail.Navigator[exploreLegend]
	var zeroNav sail.Navigator[exploreLegend]
	var nilChart *exploreChart
	num := 42

	t.Run("navigator legend order chart checks", func(t *testing.T) {
		cases := []struct {
			name string
			run  func() error
		}{
			{"nil navigator", func() error { return nilNav.Explore(model, &exploreChart{}, sail.ChartOrder, struct{}{}, noop) }},
			{"zero navigator", func() error { return zeroNav.Explore(model, &exploreChart{}, sail.ChartOrder, struct{}{}, noop) }},
			{"nil legend", func() error { return nav.Explore(nil, &exploreChart{}, sail.ChartOrder, struct{}{}, noop) }},
			{"invalid order", func() error { return nav.Explore(model, &exploreChart{}, sail.TraversalOrder("bad"), struct{}{}, noop) }},
			{"nil chart on empty legend", func() error { return nav.Explore(emptyModel, nil, sail.ChartOrder, struct{}{}, noop) }},
			{"typed nil chart on empty legend", func() error { return nav.Explore(emptyModel, nilChart, sail.ChartOrder, struct{}{}, noop) }},
			{"value chart on empty legend", func() error { return nav.Explore(emptyModel, emptyExploreChart{}, sail.ChartOrder, struct{}{}, noop) }},
			{"non-struct pointer on empty legend", func() error { return nav.Explore(emptyModel, &num, sail.ChartOrder, struct{}{}, noop) }},
			// Wrong root type caught on first present token even when no rule matches.
			{"wrong root type with no matching rules", func() error {
				return nav.Explore(model, &wrongExploreChart{}, sail.ChartOrder, struct{}{},
					live.Select[*wrongExploreChart]().Encounter(func(_ live.Encounter, s struct{}, _ *wrongExploreChart) (struct{}, error) {
						return s, nil
					}),
				)
			}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if err := tc.run(); err == nil {
					t.Fatalf("expected error for %s", tc.name)
				}
			})
		}
	})

	t.Run("empty legend with valid struct pointer succeeds", func(t *testing.T) {
		if err := nav.Explore(emptyModel, &emptyExploreChart{}, sail.ChartOrder, struct{}{}, noop); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("preflight rejects invalid rules and combinators before walking", func(t *testing.T) {
		called := false
		okRule := live.AnySpot().Encounter(func(_ live.Encounter, s struct{}, _ any) (struct{}, error) {
			called = true
			return s, nil
		})
		badCases := []struct {
			name string
			rule live.Rule[struct{}]
			want string
		}{
			{"zero rule", live.Rule[struct{}]{}, "missing encounter callback"},
			{"nil callback", live.AnySpot().Encounter[struct{}](nil), "missing encounter callback"},
			{"nil select predicate", live.Select[*exploreLeaf](nil).Encounter(func(_ live.Encounter, s struct{}, _ *exploreLeaf) (struct{}, error) { return s, nil }), "Select requires"},
			{"two select predicates", live.Select[*exploreLeaf](func(*exploreLeaf) bool { return true }, func(*exploreLeaf) bool { return true }).Encounter(func(_ live.Encounter, s struct{}, _ *exploreLeaf) (struct{}, error) { return s, nil }), "Select requires"},
			{"empty InLane method", live.Select[*exploreLeaf]().InLane("").Encounter(func(_ live.Encounter, s struct{}, _ *exploreLeaf) (struct{}, error) { return s, nil }), "InLane"},
			{"empty InLane condition", live.AnySpot().Where(live.InLane("")).Encounter(func(_ live.Encounter, s struct{}, _ any) (struct{}, error) { return s, nil }), "InLane"},
			{"empty Where", live.AnySpot().Where().Encounter(func(_ live.Encounter, s struct{}, _ any) (struct{}, error) { return s, nil }), "Where requires"},
			{"zero condition in Where", live.AnySpot().Where(live.Condition{}).Encounter(func(_ live.Encounter, s struct{}, _ any) (struct{}, error) { return s, nil }), "missing condition"},
			{"empty Field Where", live.AnySpot().Field[ensurer]().Where().Encounter(func(_ live.Encounter, s struct{}, _ any, _ ensurer) (struct{}, error) { return s, nil }), "Where requires"},
			{"nil Field predicate", live.AnySpot().Field[ensurer](nil).Encounter(func(_ live.Encounter, s struct{}, _ any, _ ensurer) (struct{}, error) { return s, nil }), "Field requires"},
			{"empty And", live.AnySpot().Where(live.And()).Encounter(func(_ live.Encounter, s struct{}, _ any) (struct{}, error) { return s, nil }), "And requires"},
			{"empty Or", live.AnySpot().Where(live.Or()).Encounter(func(_ live.Encounter, s struct{}, _ any) (struct{}, error) { return s, nil }), "Or requires"},
			{"zero Not", live.AnySpot().Where(live.Not(live.Condition{})).Encounter(func(_ live.Encounter, s struct{}, _ any) (struct{}, error) { return s, nil }), "Not condition"},
			{"empty First", live.First[struct{}](), "First requires"},
			{"broken second rule in First", live.First(okRule, live.Rule[struct{}]{}), "First rule 2"},
		}
		for _, tc := range badCases {
			t.Run(tc.name, func(t *testing.T) {
				called = false
				err := nav.Explore(model, &exploreChart{}, sail.ChartOrder, struct{}{}, tc.rule)
				if err == nil {
					t.Fatalf("expected error containing %q, got nil", tc.want)
				}
				if !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("err = %q, want substring %q", err.Error(), tc.want)
				}
				if called {
					t.Fatalf("walk started despite invalid rule configuration")
				}
			})
		}
	})
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
