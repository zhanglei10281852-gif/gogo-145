package plan

import (
	"testing"

	"batten/internal/cue"
)

// TestACueIsAsLongAsItsSlowestMove checks how long a cue runs for when it moves
// more than one hoist. Every move in a cue starts when the cue is taken, so the
// cue is over when the last of them stops - the operator cannot call the next cue
// while a bar is still travelling. Everything downstream is timed off this: the
// standby that follows, anything hung off the cue with ONEND, and the length of
// the show.
func TestACueIsAsLongAsItsSlowestMove(t *testing.T) {
	rig := `HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST CL1 LINE 10 LOW 0.5 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
HOIST TR1 LINE 18 LOW 0.5 HIGH 14.0 SPEED 1.00 ACCEL 0.50 CAPACITY 600 PARK 12.0
`

	// The slow move is written last, so a cue timed off its first move would be
	// twelve seconds short.
	slowLast, _ := compile(t, rig+`CUE 10
MOVE LX1 TO 3.0 IN 12.0
MOVE CL1 TO 2.0 IN 24.0
CUE 20
MOVE TR1 TO 6.0 IN 14.0
`)
	first, _ := slowLast.CueAt("10")
	if first.Moves != 2 {
		t.Fatalf("cue 10 has %d moves", first.Moves)
	}
	if !near(first.End, 24, 1e-9) {
		t.Fatalf("cue 10 ends at %.3f s, its slowest move takes 24 s", first.End)
	}
	if !near(first.Length(), 24, 1e-9) {
		t.Fatalf("cue 10 runs for %.3f s", first.Length())
	}
	second, _ := slowLast.CueAt("20")
	if !near(second.Start, 24, 1e-9) {
		t.Fatalf("the standby after cue 10 is taken at %.3f s, want 24", second.Start)
	}
	if !near(slowLast.Duration, 38, 1e-9) {
		t.Fatalf("the show runs %.3f s, want 38", slowLast.Duration)
	}

	// Writing the same two moves the other way round changes nothing.
	slowFirst, _ := compile(t, rig+`CUE 10
MOVE CL1 TO 2.0 IN 24.0
MOVE LX1 TO 3.0 IN 12.0
CUE 20
MOVE TR1 TO 6.0 IN 14.0
`)
	if got, _ := slowFirst.CueAt("10"); !near(got.End, 24, 1e-9) {
		t.Fatalf("with the slow move written first the cue ends at %.3f s", got.End)
	}
	if !near(slowFirst.Duration, slowLast.Duration, 1e-9) {
		t.Fatalf("the order of the moves changed the show from %.3f to %.3f s",
			slowLast.Duration, slowFirst.Duration)
	}

	// No move in a cue ends after the cue does, and one of them ends with it.
	for _, pl := range []*Plan{slowLast, slowFirst} {
		for _, entry := range pl.Cues {
			longest := 0.0
			for _, seg := range pl.Segments {
				if seg.Cue != entry.Label {
					continue
				}
				if seg.End > entry.End+1e-9 {
					t.Fatalf("%s is still moving at %.3f s after cue %s ended at %.3f s",
						seg.Hoist, seg.End, entry.Label, entry.End)
				}
				if seg.Profile.Duration > longest {
					longest = seg.Profile.Duration
				}
			}
			if !near(entry.Length(), longest, 1e-9) {
				t.Fatalf("cue %s runs for %.3f s, its slowest move takes %.3f s",
					entry.Label, entry.Length(), longest)
			}
		}
	}

	// A cue hung off the end of a multi-move cue waits for all of it.
	hung, _ := compile(t, rig+`CUE 10
MOVE LX1 TO 3.0 IN 12.0
MOVE CL1 TO 2.0 IN 24.0
CUE 20 ONEND 10 AFTER 2.0
MOVE TR1 TO 6.0 IN 14.0
`)
	if got, _ := hung.CueAt("20"); !near(got.Start, 26, 1e-9) {
		t.Fatalf("cue 20 is taken at %.3f s, want two seconds after cue 10 ended at 24", got.Start)
	}

	// A cue with a single move is as long as that move.
	single, _ := compile(t, rig+`CUE 10
MOVE CL1 TO 2.0 IN 24.0
`)
	if got, _ := single.CueAt("10"); !near(got.Length(), 24, 1e-9) {
		t.Fatalf("a single move cue runs for %.3f s", got.Length())
	}
	_ = cue.Standby
}
