package safety

import (
	"strings"
	"testing"

	"batten/internal/cue"
	"batten/internal/plan"
	"batten/internal/rig"
)

// Every rig in these tests interlocks all of its hoists, which is how a house
// rig is normally documented.
const head = `HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST CL1 LINE 10 LOW 1.0 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
HOIST TR1 LINE 18 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
HOIST TR2 LINE 20 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
ZONE  downstage LX1 TR1
ZONE  upstage   CL1 TR2
`

const zoned = `HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST CL1 LINE 10 LOW 1.0 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
HOIST TR1 LINE 18 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
ZONE  house LX1 CL1 TR1
`

func check(t *testing.T, text string) (Report, *plan.Plan, *rig.Rig) {
	t.Helper()
	show, err := cue.Parse("test", text)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	r, err := plan.Hang(show)
	if err != nil {
		t.Fatalf("hang: %v", err)
	}
	pl, err := plan.Compile(show, r)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return Check(pl, r), pl, r
}

func counts(report Report) map[string]int {
	out := make(map[string]int)
	for _, f := range report.Findings {
		out[f.Rule]++
	}
	return out
}

func message(report Report, rule string) string {
	for _, f := range report.Findings {
		if f.Rule == rule {
			return f.Message
		}
	}
	return ""
}

func TestClearShow(t *testing.T) {
	report, pl, r := check(t, zoned+`LOAD LX1 280 AS lx-bar-1
CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20
MOVE LX1 TO 12.0 IN 10.0
`)
	if !report.Clean() {
		t.Fatalf("this show should be clear, got %+v", report.Findings)
	}
	if report.Verdict() != "clear" {
		t.Fatalf("the verdict is %s", report.Verdict())
	}
	if report.Faults() != 0 || report.Notes() != 0 || len(report.Fired()) != 0 {
		t.Fatalf("the report is %+v", report)
	}
	if report.Cues != len(pl.Cues) || report.Segments != len(pl.Segments) || report.Hoists != r.Count() {
		t.Fatalf("the report does not match the show: %+v", report)
	}
	if len(Rules()) != 6 {
		t.Fatalf("there are %d rules", len(Rules()))
	}
}

func TestTravelRule(t *testing.T) {
	report, _, _ := check(t, zoned+`CUE 10
MOVE CL1 TO 0.20 IN 20.0
CUE 20
MOVE CL1 TO 12.00 IN 20.0
`)
	if counts(report)["travel"] != 1 {
		t.Fatalf("sending CL1 to 0.20 m should be a fault, got %+v", report.Findings)
	}
	got := message(report, "travel")
	for _, want := range []string{"CL1", "0.20", "1.00", "14.00"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the travel message %q says nothing about %q", got, want)
		}
	}
	if report.Faults() == 0 || report.Verdict() != Fault {
		t.Fatalf("the verdict is %s", report.Verdict())
	}
	for _, f := range report.Findings {
		if f.Rule == "travel" && (f.Cue == "" || f.SrcLine == 0) {
			t.Fatalf("a travel finding should name its cue and line: %+v", f)
		}
	}
}

func TestSpeedRule(t *testing.T) {
	report, _, _ := check(t, zoned+`CUE 10
MOVE CL1 TO 2.0 IN 11.0
CUE 20
MOVE CL1 TO 12.0 IN 20.0
`)
	if counts(report)["speed"] != 1 {
		t.Fatalf("ten metres in eleven seconds is too fast for CL1, got %+v", report.Findings)
	}
	got := message(report, "speed")
	for _, want := range []string{"CL1", "0.900"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the speed message %q says nothing about %q", got, want)
		}
	}
}

func TestLoadRule(t *testing.T) {
	report, _, _ := check(t, zoned+`LOAD TR1 780 AS truss
CUE 10
MOVE TR1 TO 6.0 IN 12.0
CUE 20
MOVE TR1 TO 12.0 IN 12.0
`)
	if counts(report)["load"] != 1 {
		t.Fatalf("780 kg on a 600 kg bar should be a fault, got %+v", report.Findings)
	}
	got := message(report, "load")
	for _, want := range []string{"TR1", "780", "600"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the load message %q says nothing about %q", got, want)
		}
	}
	// A load right on the limit is allowed.
	clear, _, _ := check(t, zoned+`LOAD TR1 600 AS truss
CUE 10
MOVE TR1 TO 6.0 IN 12.0
CUE 20
MOVE TR1 TO 12.0 IN 12.0
`)
	if counts(clear)["load"] != 0 {
		t.Fatalf("a load on the limit should pass, got %+v", clear.Findings)
	}
}

func TestInterlockRule(t *testing.T) {
	// LX1 and TR1 share zone downstage, so they may not move together.
	report, _, _ := check(t, head+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20 ONCUE 10 AFTER 2.0
MOVE TR1 TO 6.0 IN 12.0
`)
	if counts(report)["interlock"] != 1 {
		t.Fatalf("two hoists in one zone moving together should be a fault, got %+v", report.Findings)
	}
	got := message(report, "interlock")
	for _, want := range []string{"LX1", "TR1", "downstage"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the interlock message %q says nothing about %q", got, want)
		}
	}

	// Waiting for the first move to finish clears it.
	clear, _, _ := check(t, head+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20 ONEND 10 AFTER 1.0
MOVE TR1 TO 6.0 IN 12.0
CUE 30
MOVE LX1 TO 12.0 IN 10.0
CUE 40
MOVE TR1 TO 12.0 IN 12.0
`)
	if counts(clear)["interlock"] != 0 {
		t.Fatalf("cues taken one after another should be clear, got %+v", clear.Findings)
	}

	// Hoists in different zones may move together.
	apart, _, _ := check(t, head+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
MOVE CL1 TO 6.0 IN 16.0
CUE 20
MOVE LX1 TO 12.0 IN 10.0
CUE 30
MOVE CL1 TO 12.0 IN 16.0
`)
	if counts(apart)["interlock"] != 0 {
		t.Fatalf("LX1 and CL1 are in different zones, got %+v", apart.Findings)
	}
}

func TestOverlapRule(t *testing.T) {
	report, _, _ := check(t, zoned+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20 ONCUE 10 AFTER 2.0
MOVE LX1 TO 2.0 IN 10.0
CUE 30
MOVE LX1 TO 12.0 IN 16.0
`)
	if counts(report)["overlap"] != 1 {
		t.Fatalf("sending a hoist while it is still moving should be a fault, got %+v", report.Findings)
	}
	got := message(report, "overlap")
	for _, want := range []string{"LX1", "cue 20", "cue 10"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the overlap message %q says nothing about %q", got, want)
		}
	}
}

func TestParkRule(t *testing.T) {
	report, _, _ := check(t, zoned+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
`)
	if counts(report)["park"] != 1 {
		t.Fatalf("a hoist left away from park should be a note, got %+v", report.Findings)
	}
	got := message(report, "park")
	for _, want := range []string{"LX1", "6.00", "12.00"} {
		if !strings.Contains(got, want) {
			t.Fatalf("the park message %q says nothing about %q", got, want)
		}
	}
	if report.Notes() != 1 || report.Faults() != 0 || report.Verdict() != Note {
		t.Fatalf("a park note is not a fault: %+v", report)
	}
	if report.Clean() {
		t.Fatal("a note is still a finding")
	}
}

func TestFindingsAreOrderedByRule(t *testing.T) {
	report, _, _ := check(t, zoned+`LOAD TR1 900 AS truss
CUE 10
MOVE CL1 TO 0.20 IN 20.0
CUE 20 ONCUE 10 AFTER 1.0
MOVE TR1 TO 6.00 IN 12.0
`)
	if len(report.Fired()) < 3 {
		t.Fatalf("this show should trip several rules, got %v (%+v)", report.Fired(), report.Findings)
	}
	order := make(map[string]int)
	for i, rule := range Rules() {
		order[rule] = i
	}
	last := -1
	for _, f := range report.Findings {
		if order[f.Rule] < last {
			t.Fatalf("findings are out of rule order: %+v", report.Findings)
		}
		last = order[f.Rule]
	}
}
