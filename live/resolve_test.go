package live_test

import (
	"reflect"
	"testing"

	"github.com/qlustra/intel/logic"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
	"github.com/qlustra/sail/live"
)

type resolveLegend struct {
	legend.Legend `sail:"legend" mark:"rf"`
	Main          resolveMainLane `sail:"lane" lane:"main"`
}

type resolveMainLane struct {
	legend.Lane
	Optional resolveOptLeaf `sail:"spot" spot:"single"`
	Groups   []resolveGroup `sail:"spot" spot:"multi"`
	Leaves   []resolveLeaf  `sail:"spot" spot:"multi"`
}

type resolveOptLeaf struct {
	legend.Landmark `sail:"landmark" family:"opt"`
}

type resolveGroup struct {
	legend.Region `sail:"region" family:"group"`
	Name          legend.Feature  `sail:"feature" symbol:"name"`
	Main          resolveMainLane `sail:"lane" lane:"main"`
}

type resolveLeaf struct {
	legend.Landmark `sail:"landmark" family:"leaf"`
	Name            legend.Feature `sail:"feature" symbol:"name"`
}

type brokenEmbedRegion struct {
	*legend.Region
}

type brokenEmbedLandmark struct {
	*legend.Landmark
}

type locationImpostor struct{}

func (locationImpostor) ChartLocation() (*sail.ChartLocation, logic.Check) {
	return nil, logic.Ok()
}

type runnable interface {
	Run(label string)
}

type contextual interface {
	ContextTag() string
}

type valueDescriber interface {
	Describe() string
}

type cmdNode struct {
	Ran string
	Tag string
}

func (c *cmdNode) Run(label string)   { c.Ran = label }
func (c *cmdNode) ContextTag() string { return c.Tag }
func (c cmdNode) Describe() string    { return "cmd:" + c.Tag }

type plainNode struct {
	Value string
}

type promotedFields struct {
	Promoted cmdNode `rf:"leaf" name:"promoted"`
}

type resolveDefinedJobs int

type resolveChart struct {
	Ignored string
	promotedFields
	Sub struct {
		Child cmdNode `rf:"leaf" name:"child"`
	} `rf:"group" name:"sub"`
	Plain plainNode          `rf:"leaf" name:"plain"`
	Text  string             `rf:"leaf" name:"text"`
	Jobs  resolveDefinedJobs `rf:"leaf" name:"jobs"`
	Files []string           `rf:"leaf" name:"files"`
}

type otherResolveChart resolveChart

func TestResolveFieldSuccessAndMutation(t *testing.T) {
	nav, err := sail.Compile[resolveLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[resolveChart]()
	if err != nil {
		t.Fatal(err)
	}

	chartA := &resolveChart{
		Ignored:        "untouched",
		promotedFields: promotedFields{Promoted: cmdNode{Tag: "A-prom"}},
		Plain:          plainNode{Value: "A-plain"},
	}
	chartA.Sub.Child.Tag = "A-child"

	chartB := &resolveChart{
		promotedFields: promotedFields{Promoted: cmdNode{Tag: "B-prom"}},
		Plain:          plainNode{Value: "B-plain"},
	}
	chartB.Sub.Child.Tag = "B-child"

	// Locate leaves by Course and resolve via both concrete marker and live.Occurrence.
	findLeaf := func(path ...string) *resolveLeaf {
		t.Helper()
		plot := nav.PlotCourse()
		for _, g := range path[:len(path)-1] {
			plot.Waypoint(sail.Select(func(r *resolveGroup) bool { return r.Name.Get() == g }))
		}
		last := path[len(path)-1]
		plot.Waypoint(sail.Select(func(l *resolveLeaf) bool { return l.Name.Get() == last }))
		course, err := plot.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		route, err := course.RequireOneRoute(model, sail.ChartOrder)
		if err != nil {
			t.Fatal(err)
		}
		return route[len(route)-1].(*resolveLeaf)
	}

	promotedLeaf := findLeaf("promoted")
	childLeaf := findLeaf("sub", "child")
	plainLeaf := findLeaf("plain")
	textLeaf := findLeaf("text")
	subGroup := &model.Main.Groups[0]

	// Pointer-receiver interface on promoted field.
	runner, ok, err := live.ResolveField[runnable](promotedLeaf, chartA)
	if err != nil || !ok {
		t.Fatalf("ResolveField[runnable](promotedLeaf, chartA) = (%v, %v, %v), want ok", runner, ok, err)
	}
	runner.Run("go-A")
	if chartA.Promoted.Ran != "go-A" || chartB.Promoted.Ran != "" {
		t.Fatalf("unexpected mutation: A=%q B=%q", chartA.Promoted.Ran, chartB.Promoted.Ran)
	}

	// Reuse the same populated marker against a second independent Chart instance,
	// and pass the marker by value as well as by pointer.
	runnerB, ok, err := live.ResolveField[runnable](*promotedLeaf, chartB)
	if err != nil || !ok {
		t.Fatalf("ResolveField[runnable](*promotedLeaf, chartB) = (%v, %v, %v), want ok", runnerB, ok, err)
	}
	runnerB.Run("go-B")
	if chartA.Promoted.Ran != "go-A" || chartB.Promoted.Ran != "go-B" {
		t.Fatalf("chart isolation broken: A=%q B=%q", chartA.Promoted.Ran, chartB.Promoted.Ran)
	}

	// Value-receiver interface works because field.Address() is *cmdNode.
	desc, ok, err := live.ResolveField[valueDescriber](childLeaf, chartA)
	if err != nil || !ok || desc.Describe() != "cmd:A-child" {
		t.Fatalf("ResolveField[valueDescriber](childLeaf, chartA) = (%v, %v, %v)", desc, ok, err)
	}

	// Concrete pointer narrowing returns exact field address.
	plainPtr, ok, err := live.ResolveField[*plainNode](plainLeaf, chartA)
	if err != nil || !ok || plainPtr != &chartA.Plain {
		t.Fatalf("ResolveField[*plainNode] = (%p, %v, %v), want %p", plainPtr, ok, err, &chartA.Plain)
	}
	plainPtr.Value = "mutated"
	if chartA.Plain.Value != "mutated" {
		t.Fatalf("expected live mutation on chartA.Plain, got %q", chartA.Plain.Value)
	}

	// Region resolution with C = any returns addressable pointer to the live Region field.
	rawSub, ok, err := live.ResolveField[any](subGroup, chartA)
	if err != nil || !ok || rawSub != &chartA.Sub {
		t.Fatalf("ResolveField[any](subGroup, chartA) = (%p, %v, %v), want %p", rawSub, ok, err, &chartA.Sub)
	}

	// Primitive value field narrows to *string (not string) and mutates live Chart.
	if got, ok, err := live.ResolveField[string](textLeaf, chartA); err != nil || ok || got != "" {
		t.Fatalf("ResolveField[string](textLeaf) = (%q, %v, %v), want (\"\", false, nil)", got, ok, err)
	}
	textPtr, ok, err := live.ResolveField[*string](textLeaf, chartA)
	if err != nil || !ok || textPtr != &chartA.Text {
		t.Fatalf("ResolveField[*string](textLeaf) = (%p, %v, %v), want %p", textPtr, ok, err, &chartA.Text)
	}
	*textPtr = "hello"
	if chartA.Text != "hello" {
		t.Fatalf("chartA.Text = %q, want %q", chartA.Text, "hello")
	}
}

func TestResolveFieldTypeMismatchIsNotError(t *testing.T) {
	nav, err := sail.Compile[resolveLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[resolveChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &resolveChart{Plain: plainNode{Value: "v"}}

	var plainLeaf, promotedLeaf *resolveLeaf
	for i := range model.Main.Leaves {
		leaf := &model.Main.Leaves[i]
		switch leaf.Name.Get() {
		case "plain":
			plainLeaf = leaf
		case "promoted":
			promotedLeaf = leaf
		}
	}
	if plainLeaf == nil || promotedLeaf == nil {
		t.Fatal("missing expected leaves")
	}

	// Unimplemented interface returns (zero, false, nil).
	if r, ok, err := live.ResolveField[runnable](plainLeaf, chart); err != nil || ok || r != nil {
		t.Fatalf("unimplemented interface = (%v, %v, %v), want (nil, false, nil)", r, ok, err)
	}
	if c, ok, err := live.ResolveField[contextual](plainLeaf, chart); err != nil || ok || c != nil {
		t.Fatalf("unimplemented contextual = (%v, %v, %v), want (nil, false, nil)", c, ok, err)
	}

	// Non-pointer struct type C never matches field.Address().
	if v, ok, err := live.ResolveField[cmdNode](promotedLeaf, chart); err != nil || ok || v != (cmdNode{}) {
		t.Fatalf("non-pointer struct C = (%v, %v, %v), want (zero, false, nil)", v, ok, err)
	}

	// Wrong concrete pointer type returns (nil, false, nil).
	if p, ok, err := live.ResolveField[*int](plainLeaf, chart); err != nil || ok || p != nil {
		t.Fatalf("wrong pointer type = (%v, %v, %v), want (nil, false, nil)", p, ok, err)
	}
}

func TestResolveFieldErrors(t *testing.T) {
	nav, err := sail.Compile[resolveLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[resolveChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &resolveChart{}
	validLeaf := &model.Main.Leaves[0]

	var nilGroup *resolveGroup
	var nilLeaf *resolveLeaf
	var zeroGroup resolveGroup
	var zeroLeaf resolveLeaf

	t.Run("invalid or absent markers", func(t *testing.T) {
		markers := []struct {
			name   string
			marker live.Occurrence
		}{
			{"untyped nil", nil},
			{"typed nil Region", nilGroup},
			{"typed nil Landmark", nilLeaf},
			{"nil embedded *legend.Region value", brokenEmbedRegion{}},
			{"nil embedded *legend.Region pointer", &brokenEmbedRegion{}},
			{"nil embedded *legend.Landmark value", brokenEmbedLandmark{}},
			{"unpopulated Region", &zeroGroup},
			{"unpopulated Landmark", &zeroLeaf},
			{"omitted optional single Spot", &model.Main.Optional},
		}
		for _, tc := range markers {
			t.Run(tc.name, func(t *testing.T) {
				got, ok, err := live.ResolveField[any](tc.marker, chart)
				if err == nil || ok || got != nil {
					t.Fatalf("ResolveField(%s) = (%v, %v, %v), want error", tc.name, got, ok, err)
				}
			})
		}
	})

	t.Run("invalid live charts", func(t *testing.T) {
		var nilChart *resolveChart
		other := otherResolveChart{}
		chartPtr := chart
		charts := []struct {
			name  string
			chart any
		}{
			{"nil", nil},
			{"typed nil pointer", nilChart},
			{"struct value", resolveChart{}},
			{"double pointer", &chartPtr},
			{"different named struct with same layout", &other},
		}
		for _, tc := range charts {
			t.Run(tc.name, func(t *testing.T) {
				got, ok, err := live.ResolveField[any](validLeaf, tc.chart)
				if err == nil || ok || got != nil {
					t.Fatalf("ResolveField(chart=%s) = (%v, %v, %v), want error", tc.name, got, ok, err)
				}
			})
		}
	})

	t.Run("route elements resolve via live.Occurrence", func(t *testing.T) {
		plot := nav.PlotCourse()
		plot.Waypoint(sail.Select(func(r *resolveGroup) bool { return r.Name.Get() == "sub" }))
		plot.Waypoint(sail.Select(func(l *resolveLeaf) bool { return l.Name.Get() == "child" }))
		course, err := plot.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		route, err := course.RequireOneRoute(model, sail.ChartOrder)
		if err != nil {
			t.Fatal(err)
		}
		occ, ok := route[len(route)-1].(live.Occurrence)
		if !ok {
			t.Fatalf("route element %T does not satisfy live.Occurrence", route[len(route)-1])
		}
		runner, matched, err := live.ResolveField[runnable](occ, chart)
		if err != nil || !matched {
			t.Fatalf("ResolveField from Route = (%v, %v, %v), want matched", runner, matched, err)
		}
		runner.Run("from-route")
		if chart.Sub.Child.Ran != "from-route" {
			t.Fatalf("chart.Sub.Child.Ran = %q, want %q", chart.Sub.Child.Ran, "from-route")
		}
	})
}

func TestOccurrenceSealedToRegionAndLandmark(t *testing.T) {
	occType := reflect.TypeFor[live.Occurrence]()

	shouldSatisfy := []any{
		legend.Region{},
		&legend.Region{},
		legend.Landmark{},
		&legend.Landmark{},
		resolveGroup{},
		&resolveGroup{},
		resolveLeaf{},
		&resolveLeaf{},
	}
	for _, v := range shouldSatisfy {
		if !reflect.TypeOf(v).Implements(occType) {
			t.Fatalf("%T does not implement live.Occurrence", v)
		}
	}

	mustNotSatisfy := []any{
		legend.Legend{},
		&legend.Legend{},
		legend.Lane{},
		&legend.Lane{},
		legend.Feature{},
		&legend.Feature{},
		legend.Qualifier{},
		&legend.Qualifier{},
		legend.Barrel[int, any]{},
		&legend.Barrel[int, any]{},
		sail.ChartLocation{},
		&sail.ChartLocation{},
		locationImpostor{},
		&locationImpostor{},
		resolveChart{},
		&resolveChart{},
	}
	for _, v := range mustNotSatisfy {
		if reflect.TypeOf(v).Implements(occType) {
			t.Fatalf("%T unexpectedly implements live.Occurrence", v)
		}
	}
}

func TestResolveValueSuccessAndMutation(t *testing.T) {
	nav, err := sail.Compile[resolveLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[resolveChart]()
	if err != nil {
		t.Fatal(err)
	}

	chartA := &resolveChart{
		Ignored:        "untouched",
		promotedFields: promotedFields{Promoted: cmdNode{Tag: "A-prom"}},
		Plain:          plainNode{Value: "A-plain"},
		Text:           "initial",
		Jobs:           2,
		Files:          []string{"old-a", "old-b"},
	}
	chartA.Sub.Child.Tag = "A-child"

	chartB := &resolveChart{
		promotedFields: promotedFields{Promoted: cmdNode{Tag: "B-prom"}},
		Text:           "initial-B",
		Jobs:           1,
		Files:          []string{"keep-b"},
	}

	findLeaf := func(path ...string) *resolveLeaf {
		t.Helper()
		plot := nav.PlotCourse()
		for _, g := range path[:len(path)-1] {
			plot.Waypoint(sail.Select(func(r *resolveGroup) bool { return r.Name.Get() == g }))
		}
		last := path[len(path)-1]
		plot.Waypoint(sail.Select(func(l *resolveLeaf) bool { return l.Name.Get() == last }))
		course, err := plot.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		route, err := course.RequireOneRoute(model, sail.ChartOrder)
		if err != nil {
			t.Fatal(err)
		}
		return route[len(route)-1].(*resolveLeaf)
	}

	promotedLeaf := findLeaf("promoted")
	childLeaf := findLeaf("sub", "child")
	textLeaf := findLeaf("text")
	jobsLeaf := findLeaf("jobs")
	filesLeaf := findLeaf("files")
	subGroup := &model.Main.Groups[0]

	// Struct field resolved via Route element and mutated through Address.
	promVal, err := live.ResolveValue(promotedLeaf, chartA)
	if err != nil || promVal == nil {
		t.Fatalf("ResolveValue(promotedLeaf, chartA) = (%v, %v)", promVal, err)
	}
	promAddr, check := promVal.Address()
	if !check.OK() {
		t.Fatal(check)
	}
	promAddr.(*cmdNode).Run("val-A")
	if chartA.Promoted.Ran != "val-A" || chartB.Promoted.Ran != "" {
		t.Fatalf("unexpected mutation: A=%q B=%q", chartA.Promoted.Ran, chartB.Promoted.Ran)
	}

	// Same marker passed by value resolves against a second independent Chart.
	promValB, err := live.ResolveValue(*promotedLeaf, chartB)
	if err != nil {
		t.Fatalf("ResolveValue(*promotedLeaf, chartB) error: %v", err)
	}
	promAddrB, check := promValB.Address()
	if !check.OK() {
		t.Fatal(check)
	}
	promAddrB.(*cmdNode).Run("val-B")
	if chartA.Promoted.Ran != "val-A" || chartB.Promoted.Ran != "val-B" {
		t.Fatalf("chart isolation broken: A=%q B=%q", chartA.Promoted.Ran, chartB.Promoted.Ran)
	}

	// Primitive field written via checked SetString.
	textVal, err := live.ResolveValue(textLeaf, chartA)
	if err != nil {
		t.Fatalf("ResolveValue(textLeaf) error: %v", err)
	}
	if check := textVal.SetString("updated"); !check.OK() {
		t.Fatal(check)
	}
	if chartA.Text != "updated" || chartB.Text != "initial-B" {
		t.Fatalf("Text = A:%q B:%q", chartA.Text, chartB.Text)
	}

	// Defined-type primitive field written via SetInt.
	jobsVal, err := live.ResolveValue(jobsLeaf, chartA)
	if err != nil {
		t.Fatalf("ResolveValue(jobsLeaf) error: %v", err)
	}
	if check := jobsVal.SetInt(8); !check.OK() {
		t.Fatal(check)
	}
	if chartA.Jobs != 8 || chartB.Jobs != 1 {
		t.Fatalf("Jobs = A:%d B:%d", chartA.Jobs, chartB.Jobs)
	}

	// Slice field cleared and grown via AsSlice().Clear() + AppendZero().
	filesVal, err := live.ResolveValue(filesLeaf, chartA)
	if err != nil {
		t.Fatalf("ResolveValue(filesLeaf) error: %v", err)
	}
	sliceVal, check := filesVal.AsSlice()
	if !check.OK() {
		t.Fatal(check)
	}
	if check := sliceVal.Clear(); !check.OK() {
		t.Fatal(check)
	}
	for _, name := range []string{"alpha.go", "beta.go"} {
		elem, check := sliceVal.AppendZero()
		if !check.OK() {
			t.Fatal(check)
		}
		if check := elem.SetString(name); !check.OK() {
			t.Fatal(check)
		}
	}
	if !reflect.DeepEqual(chartA.Files, []string{"alpha.go", "beta.go"}) {
		t.Fatalf("chartA.Files = %v, want [alpha.go beta.go]", chartA.Files)
	}
	if !reflect.DeepEqual(chartB.Files, []string{"keep-b"}) {
		t.Fatalf("chartB.Files mutated: %v", chartB.Files)
	}

	// Region and nested child resolve cleanly via AsStruct().
	subVal, err := live.ResolveValue(subGroup, chartA)
	if err != nil {
		t.Fatalf("ResolveValue(subGroup) error: %v", err)
	}
	subAddr, check := subVal.Address()
	if !check.OK() || subAddr != &chartA.Sub {
		t.Fatalf("subGroup address = (%p, %v), want %p", subAddr, check, &chartA.Sub)
	}
	childVal, err := live.ResolveValue(childLeaf, chartA)
	if err != nil {
		t.Fatalf("ResolveValue(childLeaf) error: %v", err)
	}
	if _, check := childVal.AsStruct(); !check.OK() {
		t.Fatalf("childLeaf AsStruct failed: %v", check)
	}
}

func TestResolveValueErrors(t *testing.T) {
	nav, err := sail.Compile[resolveLegend]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[resolveChart]()
	if err != nil {
		t.Fatal(err)
	}
	chart := &resolveChart{}
	validLeaf := &model.Main.Leaves[0]

	var nilGroup *resolveGroup
	var nilLeaf *resolveLeaf
	var zeroGroup resolveGroup
	var zeroLeaf resolveLeaf

	t.Run("invalid or absent markers", func(t *testing.T) {
		markers := []struct {
			name   string
			marker live.Occurrence
		}{
			{"untyped nil", nil},
			{"typed nil Region", nilGroup},
			{"typed nil Landmark", nilLeaf},
			{"nil embedded *legend.Region value", brokenEmbedRegion{}},
			{"nil embedded *legend.Region pointer", &brokenEmbedRegion{}},
			{"nil embedded *legend.Landmark value", brokenEmbedLandmark{}},
			{"unpopulated Region", &zeroGroup},
			{"unpopulated Landmark", &zeroLeaf},
			{"omitted optional single Spot", &model.Main.Optional},
		}
		for _, tc := range markers {
			t.Run(tc.name, func(t *testing.T) {
				got, err := live.ResolveValue(tc.marker, chart)
				if err == nil || got != nil {
					t.Fatalf("ResolveValue(%s) = (%v, %v), want error", tc.name, got, err)
				}
			})
		}
	})

	t.Run("invalid live charts", func(t *testing.T) {
		var nilChart *resolveChart
		other := otherResolveChart{}
		chartPtr := chart
		charts := []struct {
			name  string
			chart any
		}{
			{"nil", nil},
			{"typed nil pointer", nilChart},
			{"struct value", resolveChart{}},
			{"double pointer", &chartPtr},
			{"different named struct with same layout", &other},
		}
		for _, tc := range charts {
			t.Run(tc.name, func(t *testing.T) {
				got, err := live.ResolveValue(validLeaf, tc.chart)
				if err == nil || got != nil {
					t.Fatalf("ResolveValue(chart=%s) = (%v, %v), want error", tc.name, got, err)
				}
			})
		}
	})
}
