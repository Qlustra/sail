package main

import (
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
