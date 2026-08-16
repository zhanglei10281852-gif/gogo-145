package rig

import (
	"strings"
	"testing"
)

func sample() Hoist {
	return Hoist{ID: "LX1", Line: 4, Low: 0.5, High: 14, Speed: 1.2, Accel: 0.6, Capacity: 500}
}

func populated(t *testing.T) *Rig {
	t.Helper()
	r := New()
	for _, h := range []Hoist{
		{ID: "LX1", Line: 4, Low: 0.5, High: 14, Speed: 1.2, Accel: 0.6, Capacity: 500, Park: 12},
		{ID: "CL1", Line: 10, Low: 0.5, High: 14, Speed: 0.9, Accel: 0.45, Capacity: 400, Park: 12},
		{ID: "TR1", Line: 18, Low: 0.5, High: 14, Speed: 1.0, Accel: 0.5, Capacity: 600, Park: 12},
	} {
		if err := r.Add(h); err != nil {
			t.Fatalf("add %s: %v", h.ID, err)
		}
	}
	return r
}

func TestAddAndLookUp(t *testing.T) {
	r := populated(t)
	if r.Count() != 3 {
		t.Fatalf("the rig carries %d hoists", r.Count())
	}
	if !r.Has("CL1") || r.Has("nope") {
		t.Fatal("Has does not agree with what was hung")
	}
	got, ok := r.Hoist("CL1")
	if !ok || got.Line != 10 || got.Capacity != 400 {
		t.Fatalf("CL1 is %+v", got)
	}
	if _, ok := r.Hoist("nope"); ok {
		t.Fatal("an unhung hoist should not be found")
	}
	online, ok := r.OnLine(18)
	if !ok || online.ID != "TR1" {
		t.Fatalf("line 18 carries %+v", online)
	}
	if _, ok := r.OnLine(19); ok {
		t.Fatal("line 19 carries nothing")
	}
	if got := got.Travel(); got != 13.5 {
		t.Fatalf("CL1 travels %.2f m", got)
	}
}

func TestAddRejectsNonsense(t *testing.T) {
	cases := []struct {
		name  string
		hoist Hoist
		want  string
	}{
		{"no name", Hoist{Line: 1, Low: 0, High: 1, Speed: 1, Accel: 1, Capacity: 1}, "needs a name"},
		{"line zero", Hoist{ID: "A", Line: 0, Low: 0, High: 1, Speed: 1, Accel: 1, Capacity: 1}, "numbered from 1"},
		{"below stage", Hoist{ID: "A", Line: 1, Low: -1, High: 1, Speed: 1, Accel: 1, Capacity: 1}, "below the stage floor"},
		{"upside down", Hoist{ID: "A", Line: 1, Low: 5, High: 5, Speed: 1, Accel: 1, Capacity: 1}, "at or below its in height"},
		{"no speed", Hoist{ID: "A", Line: 1, Low: 0, High: 5, Speed: 0, Accel: 1, Capacity: 1}, "top speed"},
		{"no ramp", Hoist{ID: "A", Line: 1, Low: 0, High: 5, Speed: 1, Accel: 0, Capacity: 1}, "ramp rate"},
		{"no capacity", Hoist{ID: "A", Line: 1, Low: 0, High: 5, Speed: 1, Accel: 1, Capacity: 0}, "safe working load"},
		{"park outside", Hoist{ID: "A", Line: 1, Low: 2, High: 5, Speed: 1, Accel: 1, Capacity: 1, Park: 9}, "outside its"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := New()
			err := r.Add(tc.hoist)
			if err == nil {
				t.Fatalf("%s should be refused", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s gave %q, want something about %q", tc.name, err, tc.want)
			}
		})
	}

	r := New()
	if err := r.Add(sample()); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := r.Add(sample()); err == nil {
		t.Fatal("one hoist cannot be hung twice")
	}
	twin := sample()
	twin.ID = "LX2"
	err := r.Add(twin)
	if err == nil || !strings.Contains(err.Error(), "line 4 already carries LX1") {
		t.Fatalf("two hoists on one line gave %v", err)
	}
	// A hoist with no park height parks out of the way.
	high := sample()
	high.ID = "LX9"
	high.Line = 9
	if err := r.Add(high); err != nil {
		t.Fatalf("add: %v", err)
	}
	got, _ := r.Hoist("LX9")
	if got.Park != got.High {
		t.Fatalf("LX9 parks at %.2f, its out height is %.2f", got.Park, got.High)
	}
}

func TestHoistsAreListedInLineOrder(t *testing.T) {
	r := populated(t)
	listed := r.Hoists()
	if len(listed) != 3 {
		t.Fatalf("%d hoists listed", len(listed))
	}
	previous := 0
	for _, h := range listed {
		if h.Line <= previous {
			t.Fatalf("the list is not in line order: %+v", listed)
		}
		previous = h.Line
	}
	if listed[0].ID != "LX1" || listed[2].ID != "TR1" {
		t.Fatalf("the list reads %s to %s", listed[0].ID, listed[2].ID)
	}
	if len(r.Hoists()) != r.Count() {
		t.Fatal("the list should hold every hoist on the rig")
	}
}

func TestHangAndPark(t *testing.T) {
	r := populated(t)
	if err := r.Hang("LX1", 280, "lx-bar-1"); err != nil {
		t.Fatalf("hang: %v", err)
	}
	got, _ := r.Hoist("LX1")
	if got.Load != 280 || got.Payload != "lx-bar-1" {
		t.Fatalf("LX1 carries %+v", got)
	}
	if got.Spare() != 220 {
		t.Fatalf("LX1 has %.0f kg spare", got.Spare())
	}
	if r.Load() != 280 {
		t.Fatalf("the rig carries %.0f kg", r.Load())
	}
	if err := r.Hang("nope", 10, "x"); err == nil {
		t.Fatal("an unhung hoist cannot be loaded")
	}
	if err := r.Hang("LX1", -5, "x"); err == nil {
		t.Fatal("a negative load is not a load")
	}

	if err := r.SetPark("LX1", 9); err != nil {
		t.Fatalf("park: %v", err)
	}
	got, _ = r.Hoist("LX1")
	if got.Park != 9 {
		t.Fatalf("LX1 parks at %.2f", got.Park)
	}
	if err := r.SetPark("LX1", 20); err == nil {
		t.Fatal("a hoist cannot park outside its travel")
	}
	if err := r.SetPark("nope", 1); err == nil {
		t.Fatal("an unhung hoist cannot be parked")
	}
	if !got.Within(9) || got.Within(20) || got.Within(-1) {
		t.Fatalf("Within is wrong for %+v", got)
	}
}

func TestInterlock(t *testing.T) {
	r := populated(t)
	if err := r.Interlock("midstage", []string{"LX1", "CL1"}); err != nil {
		t.Fatalf("interlock: %v", err)
	}
	zone := r.ZoneOf("LX1")
	if zone == nil || zone.Name != "midstage" {
		t.Fatalf("LX1 is in zone %+v", zone)
	}
	if len(zone.Members) != 2 || zone.Members[0] != "CL1" || zone.Members[1] != "LX1" {
		t.Fatalf("midstage holds %v", zone.Members)
	}
	if r.ZoneOf("TR1") != nil {
		t.Fatal("TR1 is interlocked with nothing")
	}
	if loose := r.Unzoned(); len(loose) != 1 || loose[0] != "TR1" {
		t.Fatalf("the loose hoists are %v", loose)
	}

	// Extending a zone is fine, moving a hoist to another zone is not.
	if err := r.Interlock("midstage", []string{"LX1", "TR1"}); err != nil {
		t.Fatalf("extend: %v", err)
	}
	if len(r.ZoneOf("TR1").Members) != 3 {
		t.Fatalf("midstage now holds %v", r.ZoneOf("TR1").Members)
	}
	err := r.Interlock("upstage", []string{"TR1", "CL1"})
	if err == nil || !strings.Contains(err.Error(), "already interlocked in zone midstage") {
		t.Fatalf("moving a hoist between zones gave %v", err)
	}

	for _, tc := range []struct {
		name    string
		zone    string
		members []string
		want    string
	}{
		{"no name", "", []string{"LX1", "CL1"}, "needs a name"},
		{"one hoist", "solo", []string{"LX1"}, "at least 2"},
		{"unknown hoist", "ghost", []string{"nope", "CL1"}, "not on the rig"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := r.Interlock(tc.zone, tc.members); err == nil ||
				!strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s gave %v", tc.name, err)
			}
		})
	}

	zones := r.Zones()
	if len(zones) != 1 || zones[0].Name != "midstage" {
		t.Fatalf("the rig has zones %+v", zones)
	}
	// The zone list belongs to the caller.
	zones[0].Members[0] = "changed"
	if r.ZoneOf("LX1").Members[0] == "changed" {
		t.Fatal("editing the listed zone changed the rig")
	}
}

func TestPlot(t *testing.T) {
	r := populated(t)
	_ = r.Hang("LX1", 280, "lx-bar-1")
	_ = r.Interlock("midstage", []string{"LX1", "CL1"})
	drawn := r.Plot()
	for _, want := range []string{"line", "LX1", "lx-bar-1", "midstage", "3 hoists", "280 kg hanging", "1 interlock zones"} {
		if !strings.Contains(drawn, want) {
			t.Fatalf("the plot has no %q:\n%s", want, drawn)
		}
	}
	lines := strings.Split(strings.TrimRight(drawn, "\n"), "\n")
	if len(lines) != 5 {
		t.Fatalf("the plot has %d lines:\n%s", len(lines), drawn)
	}
	if !strings.Contains(lines[3], "TR1") || !strings.Contains(lines[3], " - ") {
		t.Fatalf("TR1 should be listed with no zone:\n%s", lines[3])
	}
}
