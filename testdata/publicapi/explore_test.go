package main

import (
	"reflect"
	"testing"

	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
	"github.com/qlustra/sail/live"
)

type apiExploreLegend struct {
	legend.Legend `sail:"legend" mark:"api" legend:"api_explore"`
	Body          apiExploreLane `sail:"lane" lane:"body"`
}

type apiExploreLane struct {
	legend.Lane
	Items []apiExploreItem `sail:"spot" spot:"multi"`
}

type apiExploreItem struct {
	legend.Landmark `sail:"landmark" family:"item"`
	Name            legend.Feature `sail:"feature" symbol:"name"`
}

type apiLiveField struct {
	Count int
}

type apiCounter interface {
	Inc()
}

func (f *apiLiveField) Inc() { f.Count++ }

type apiExploreChart struct {
	Alpha apiLiveField `api:"item" name:"alpha"`
	Tags  []string     `api:"item" name:"tags"`
}

func TestPublicAPIExplore(t *testing.T) {
	nav, err := sail.Compile[apiExploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[apiExploreChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &apiExploreChart{}
	var seenLoc *sail.ChartLocation
	err = nav.Explore(model, chart, sail.ChartOrder, struct{}{},
		live.First(
			live.Select[*apiExploreItem]().
				Where(live.InLane("body")).
				Field[apiCounter]().
				Encounter(func(at live.Encounter, s struct{}, item *apiExploreItem, c apiCounter) (struct{}, error) {
					seenLoc = at.Location()
					if item.Name.Get() == "alpha" {
						c.Inc()
					}
					return s, nil
				}),
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	if chart.Alpha.Count != 1 {
		t.Fatalf("chart.Alpha.Count = %d, want 1", chart.Alpha.Count)
	}
	if seenLoc == nil {
		t.Fatal("expected non-nil *sail.ChartLocation from live.Encounter.Location()")
	}
}

func TestPublicAPIResolveField(t *testing.T) {
	nav, err := sail.Compile[apiExploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[apiExploreChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &apiExploreChart{}
	var marker live.Occurrence = &model.Body.Items[0]

	counter, ok, err := live.ResolveField[apiCounter](marker, chart)
	if err != nil || !ok {
		t.Fatalf("live.ResolveField[apiCounter] = (%v, %v, %v), want ok", counter, ok, err)
	}
	counter.Inc()
	if chart.Alpha.Count != 1 {
		t.Fatalf("chart.Alpha.Count = %d, want 1", chart.Alpha.Count)
	}

	if _, ok, err := live.ResolveField[*string](marker, chart); err != nil || ok {
		t.Fatalf("live.ResolveField[*string] = (_, %v, %v), want (false, nil)", ok, err)
	}
}

func TestPublicAPIChartLocationIntrospection(t *testing.T) {
	nav, err := sail.Compile[apiExploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[apiExploreChart]()
	if err != nil {
		t.Fatal(err)
	}

	loc, check := model.Body.Items[1].ChartLocation()
	if !check.OK() || loc == nil {
		t.Fatalf("ChartLocation failed: %v", check)
	}
	fieldType, check := loc.FieldType()
	if !check.OK() || fieldType.CapturedType() != reflect.TypeFor[[]string]() {
		t.Fatalf("FieldType = (%v, %v), want []string", fieldType, check)
	}
	names, check := loc.FieldNames()
	if !check.OK() || !reflect.DeepEqual(names, []string{"Tags"}) {
		t.Fatalf("FieldNames = (%v, %v), want [Tags]", names, check)
	}
	path, check := loc.FieldPath()
	if !check.OK() || path != "Tags" {
		t.Fatalf("FieldPath = (%q, %v), want %q", path, check, "Tags")
	}
}

func TestPublicAPIResolveValue(t *testing.T) {
	nav, err := sail.Compile[apiExploreLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[apiExploreChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &apiExploreChart{Tags: []string{"old"}}
	var marker live.Occurrence = &model.Body.Items[1]

	val, err := live.ResolveValue(marker, chart)
	if err != nil {
		t.Fatalf("live.ResolveValue failed: %v", err)
	}
	slice, check := val.AsSlice()
	if !check.OK() {
		t.Fatalf("AsSlice failed: %v", check)
	}
	if check := slice.Clear(); !check.OK() {
		t.Fatalf("Clear failed: %v", check)
	}
	elem, check := slice.AppendZero()
	if !check.OK() {
		t.Fatalf("AppendZero failed: %v", check)
	}
	if check := elem.SetString("fresh"); !check.OK() {
		t.Fatalf("SetString failed: %v", check)
	}
	if !reflect.DeepEqual(chart.Tags, []string{"fresh"}) {
		t.Fatalf("chart.Tags = %v, want [fresh]", chart.Tags)
	}
}
