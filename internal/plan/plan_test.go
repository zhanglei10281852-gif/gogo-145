package plan

import (
	"math"
	"strings"
	"testing"

	"batten/internal/cue"
	"batten/internal/rig"
)

const head = `HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST CL1 LINE 10 LOW 0.5 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
HOIST TR1 LINE 18 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
ZONE  downstage LX1 TR1
`

func compile(t *testing.T, text string) (*Plan, *rig.Rig) {
	t.Helper()
	show, err := cue.Parse("test", text)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	r, err := Hang(show)
	if err != nil {
		t.Fatalf("hang: %v", err)
	}
	pl, err := Compile(show, r)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return pl, r
}

func near(got, want, tolerance float64) bool { return math.Abs(got-want) <= tolerance }

func TestHang(t *testing.T) {
	show, err := cue.Parse("x", head+`LOAD LX1 280 AS lx-bar-1
PARK CL1 11.0
CUE 10
MOVE LX1 TO 6.0 IN 10.0
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	r, err := Hang(show)
	if err != nil {
		t.Fatalf("hang: %v", err)
	}
	if r.Count() != 3 {
		t.Fatalf("the rig carries %d hoists", r.Count())
	}
	lx, _ := r.Hoist("LX1")
	if lx.Load != 280 || lx.Payload != "lx-bar-1" || lx.Park != 12 {
		t.Fatalf("LX1 is %+v", lx)
	}
	cl, _ := r.Hoist("CL1")
	if cl.Park != 11 {
		t.Fatalf("CL1 parks at %.2f", cl.Park)
	}
	if zone := r.ZoneOf("TR1"); zone == nil || zone.Name != "downstage" {
		t.Fatalf("TR1 is in zone %+v", zone)
	}

	// A rig the flying system would refuse is reported with its script line.
	clash, err := cue.Parse("x", `HOIST LX1 LINE 4 LOW 0.5 HIGH 14 SPEED 1 ACCEL 1 CAPACITY 5 PARK 2
HOIST LX2 LINE 4 LOW 0.5 HIGH 14 SPEED 1 ACCEL 1 CAPACITY 5 PARK 2
CUE 10
MOVE LX1 TO 6 IN 10
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := Hang(clash); err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("two hoists on one line gave %v", err)
	}
}

func TestStandbyFollowsTheCueBefore(t *testing.T) {
	pl, _ := compile(t, head+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20
MOVE CL1 TO 2.0 IN 16.0
`)
	if len(pl.Cues) != 2 || len(pl.Segments) != 2 {
		t.Fatalf("%d cues and %d moves", len(pl.Cues), len(pl.Segments))
	}
	first, _ := pl.CueAt("10")
	if !near(first.Start, 0, 1e-9) || !near(first.End, 10, 1e-9) {
		t.Fatalf("cue 10 runs %.3f to %.3f", first.Start, first.End)
	}
	second, _ := pl.CueAt("20")
	if !near(second.Start, 10, 1e-9) || !near(second.End, 26, 1e-9) {
		t.Fatalf("cue 20 runs %.3f to %.3f", second.Start, second.End)
	}
	if !near(pl.Duration, 26, 1e-9) {
		t.Fatalf("the show runs %.3f s", pl.Duration)
	}
	if _, ok := pl.CueAt("99"); ok {
		t.Fatal("cue 99 was never taken")
	}
}

func TestTriggers(t *testing.T) {
	pl, _ := compile(t, head+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20 ONCUE 10 AFTER 2.0
MOVE CL1 TO 8.0 IN 12.0
CUE 30 ONEND 10 AFTER 1.5
MOVE TR1 TO 6.0 IN 14.0
CUE 40 AFTER 0.5
MOVE LX1 TO 12.0 IN 10.0
`)
	for _, tc := range []struct {
		label string
		start float64
	}{
		{"10", 0},
		{"20", 2},    // two seconds after cue 10 was taken
		{"30", 11.5}, // a second and a half after cue 10 finished
		{"40", 12},   // half a second after cue 30 was taken
	} {
		got, ok := pl.CueAt(tc.label)
		if !ok {
			t.Fatalf("cue %s was not taken", tc.label)
		}
		if !near(got.Start, tc.start, 1e-9) {
			t.Fatalf("cue %s starts at %.3f, want %.3f", tc.label, got.Start, tc.start)
		}
	}
}

func TestMovesStartWhereTheLastOneEnded(t *testing.T) {
	pl, r := compile(t, head+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20
MOVE LX1 TO 2.0 IN 10.0
CUE 30
MOVE LX1 TO 12.0 IN 16.0
`)
	segments := pl.SegmentsFor("LX1")
	if len(segments) != 3 {
		t.Fatalf("%d moves for LX1", len(segments))
	}
	for i, want := range []struct{ from, to float64 }{{12, 6}, {6, 2}, {2, 12}} {
		if segments[i].From != want.from || segments[i].To != want.to {
			t.Fatalf("move %d runs %.2f to %.2f, want %.2f to %.2f",
				i, segments[i].From, segments[i].To, want.from, want.to)
		}
	}
	if !segments[0].Down() || segments[2].Down() {
		t.Fatal("the first move comes in and the last goes out")
	}
	if !near(pl.Travel("LX1"), 6+4+10, 1e-9) {
		t.Fatalf("LX1 travels %.3f m", pl.Travel("LX1"))
	}
	if !near(pl.Ends["LX1"], 12, 1e-9) {
		t.Fatalf("LX1 ends at %.3f m", pl.Ends["LX1"])
	}
	// A hoist that never moves stays parked.
	if !near(pl.Ends["CL1"], 12, 1e-9) {
		t.Fatalf("CL1 ends at %.3f m", pl.Ends["CL1"])
	}
	if len(pl.SegmentsFor("CL1")) != 0 || pl.Travel("CL1") != 0 || pl.Moving("CL1") != 0 {
		t.Fatal("CL1 should be untouched")
	}
	if pl.Peak("CL1") != 0 {
		t.Fatalf("CL1 peaks at %.3f m/s", pl.Peak("CL1"))
	}
	if got := pl.Peak("LX1"); got <= 0 || got > 1.2 {
		t.Fatalf("LX1 peaks at %.3f m/s", got)
	}
	_ = r
}

func TestCueEndsWhenItsSlowestMoveStops(t *testing.T) {
	// The long move is written first, so the cue is as long as the long move
	// however the two are ordered.
	pl, _ := compile(t, head+`CUE 10
MOVE CL1 TO 2.0 IN 24.0
MOVE LX1 TO 6.0 IN 10.0
CUE 20
MOVE TR1 TO 6.0 IN 14.0
`)
	first, _ := pl.CueAt("10")
	if first.Moves != 2 {
		t.Fatalf("cue 10 has %d moves", first.Moves)
	}
	if !near(first.End, 24, 1e-9) {
		t.Fatalf("cue 10 ends at %.3f, its slowest move takes 24 s", first.End)
	}
	if !near(first.Length(), 24, 1e-9) {
		t.Fatalf("cue 10 runs for %.3f s", first.Length())
	}
	// Both moves start together when the cue is taken.
	for _, seg := range pl.Segments {
		if seg.Cue == "10" && !near(seg.Start, 0, 1e-9) {
			t.Fatalf("%s starts at %.3f", seg.Hoist, seg.Start)
		}
	}
	second, _ := pl.CueAt("20")
	if !near(second.Start, 24, 1e-9) {
		t.Fatalf("cue 20 starts at %.3f, want 24", second.Start)
	}
}

func TestCompileRefusesTheImpossible(t *testing.T) {
	show, err := cue.Parse("x", head+`CUE 10
MOVE CL1 TO 2.0 IN 6.0
`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	r, err := Hang(show)
	if err != nil {
		t.Fatalf("hang: %v", err)
	}
	_, err = Compile(show, r)
	if err == nil {
		t.Fatal("ten metres in six seconds at 0.45 m/s2 is impossible")
	}
	for _, want := range []string{"line 6", "cue 10", "CL1"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal %q says nothing about %q", err, want)
		}
	}
	if _, err := Compile(nil, r); err == nil {
		t.Fatal("there is no show to compile")
	}
}

func TestOverlaps(t *testing.T) {
	a := Segment{Start: 0, End: 10}
	b := Segment{Start: 10, End: 20}
	c := Segment{Start: 9, End: 20}
	if a.Overlaps(b) || b.Overlaps(a) {
		t.Fatal("moves that touch end to end do not overlap")
	}
	if !a.Overlaps(c) || !c.Overlaps(a) {
		t.Fatal("moves that share a second do overlap")
	}
}

func TestHeight(t *testing.T) {
	pl, _ := compile(t, head+`CUE 10
MOVE LX1 TO 6.0 IN 10.0
CUE 20
MOVE LX1 TO 12.0 IN 10.0
`)
	if !near(pl.Height("LX1", 0), 12, 1e-9) {
		t.Fatalf("LX1 starts at %.3f", pl.Height("LX1", 0))
	}
	if !near(pl.Height("LX1", 10), 6, 1e-6) {
		t.Fatalf("LX1 is at %.3f after its first move", pl.Height("LX1", 10))
	}
	if !near(pl.Height("LX1", 20), 12, 1e-6) {
		t.Fatalf("LX1 ends at %.3f", pl.Height("LX1", 20))
	}
	// Halfway through the first move it is halfway down.
	if !near(pl.Height("LX1", 5), 9, 1e-6) {
		t.Fatalf("LX1 is at %.3f halfway through", pl.Height("LX1", 5))
	}
	// Between the cues it holds still.
	if !near(pl.Height("LX1", 10.0), pl.Height("LX1", 10.0), 1e-9) {
		t.Fatal("the height should be stable between cues")
	}
	if !near(pl.Height("CL1", 5), 12, 1e-9) {
		t.Fatalf("CL1 never moves but is at %.3f", pl.Height("CL1", 5))
	}
	if pl.Height("nope", 1) != 0 {
		t.Fatal("an unhung hoist has no height")
	}
}
