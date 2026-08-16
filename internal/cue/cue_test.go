package cue

import (
	"strings"
	"testing"
)

const rigHead = `HOIST LX1 LINE 4  LOW 0.5 HIGH 14.0 SPEED 1.20 ACCEL 0.60 CAPACITY 500 PARK 12.0
HOIST CL1 LINE 10 LOW 0.5 HIGH 14.0 SPEED 0.90 ACCEL 0.45 CAPACITY 400 PARK 12.0
`

const full = rigHead + `# the body
LOAD LX1 280 AS lx-bar-1
PARK CL1 11.0
ZONE midstage LX1 CL1
CUE 10
MOVE LX1 TO 6.0 IN 8.0
CUE 20 AFTER 2.0
MOVE CL1 TO 2.0 AT 0.5
CUE 30 ONEND 10 AFTER 1.5
MOVE LX1 TO 12.0 IN 8.0
CUE 40 ONCUE 20 AFTER 0.5
MOVE CL1 TO 11.0 IN 20.0
`

func TestParseFullScript(t *testing.T) {
	show, err := Parse("full", full)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if show.Name != "full" {
		t.Fatalf("the show is named %q", show.Name)
	}
	if len(show.Hoists) != 2 {
		t.Fatalf("%d hoists: %+v", len(show.Hoists), show.Hoists)
	}
	lx := show.Hoists[0]
	if lx.ID != "LX1" || lx.Line != 4 || lx.Low != 0.5 || lx.High != 14 ||
		lx.Speed != 1.2 || lx.Accel != 0.6 || lx.Capacity != 500 {
		t.Fatalf("LX1 is %+v", lx)
	}
	if lx.SrcLine != 1 {
		t.Fatalf("LX1 is declared on line %d", lx.SrcLine)
	}
	// HOIST declares a park height, and a later PARK overrides it.
	if len(show.Parks) != 3 {
		t.Fatalf("%d park heights: %+v", len(show.Parks), show.Parks)
	}
	last := show.Parks[len(show.Parks)-1]
	if last.ID != "CL1" || last.Height != 11 {
		t.Fatalf("the last park is %+v", last)
	}
	if len(show.Loads) != 1 || show.Loads[0].Kilograms != 280 || show.Loads[0].Payload != "lx-bar-1" {
		t.Fatalf("the loads are %+v", show.Loads)
	}
	if len(show.Zones) != 1 || show.Zones[0].Name != "midstage" || len(show.Zones[0].Members) != 2 {
		t.Fatalf("the zones are %+v", show.Zones)
	}

	if len(show.Cues) != 4 {
		t.Fatalf("%d cues", len(show.Cues))
	}
	if show.Moves() != 4 {
		t.Fatalf("%d moves", show.Moves())
	}
	first := show.Cues[0]
	if first.Label != "10" || first.Trigger != Standby || first.Ref != "" {
		t.Fatalf("cue 10 is %+v", first)
	}
	if len(first.Moves) != 1 || first.Moves[0].Hoist != "LX1" || first.Moves[0].To != 6 ||
		first.Moves[0].Seconds != 8 || !first.Moves[0].Timed() {
		t.Fatalf("cue 10 moves %+v", first.Moves)
	}
	// AFTER on its own hangs the cue off the one before it.
	if show.Cues[1].Trigger != OnCue || show.Cues[1].Ref != "10" || show.Cues[1].Delay != 2 {
		t.Fatalf("cue 20 is %+v", show.Cues[1])
	}
	if show.Cues[1].Moves[0].Speed != 0.5 || show.Cues[1].Moves[0].Timed() {
		t.Fatalf("cue 20 moves %+v", show.Cues[1].Moves)
	}
	if show.Cues[2].Trigger != OnEnd || show.Cues[2].Ref != "10" || show.Cues[2].Delay != 1.5 {
		t.Fatalf("cue 30 is %+v", show.Cues[2])
	}
	if show.Cues[3].Trigger != OnCue || show.Cues[3].Ref != "20" {
		t.Fatalf("cue 40 is %+v", show.Cues[3])
	}

	got, ok := show.Cue("30")
	if !ok || got.Label != "30" {
		t.Fatalf("Cue(30) gave %+v", got)
	}
	if _, ok := show.Cue("99"); ok {
		t.Fatal("cue 99 is not in the stack")
	}
}

func TestCommentsAndBlankLines(t *testing.T) {
	text := "\n# nothing\n   \n" + rigHead + "CUE 10 # take it\nMOVE LX1 TO 6.0 IN 8.0\n\n"
	show, err := Parse("x", text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(show.Cues) != 1 || show.Cues[0].SrcLine != 6 {
		t.Fatalf("the cue is %+v", show.Cues)
	}
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{"unknown command", rigHead + "FLY LX1\n", "not a cue script command"},
		{"hoist arity", "HOIST LX1 LINE 4 LOW 0.5\n", "HOIST needs a name"},
		{"hoist keyword", "HOIST LX1 ROW 4 LOW 0.5 HIGH 14 SPEED 1 ACCEL 1 CAPACITY 5 PARK 2\n", "expects LINE"},
		{"hoist park keyword", "HOIST LX1 LINE 4 LOW 0.5 HIGH 14 SPEED 1 ACCEL 1 CAPACITY 5 HOME 2\n", "expects PARK"},
		{"hoist line word", "HOIST LX1 LINE four LOW 0.5 HIGH 14 SPEED 1 ACCEL 1 CAPACITY 5 PARK 2\n", "not a line number"},
		{"hoist number", "HOIST LX1 LINE 4 LOW deep HIGH 14 SPEED 1 ACCEL 1 CAPACITY 5 PARK 2\n", "not a number"},
		{"hoist twice", rigHead + "HOIST LX1 LINE 9 LOW 0.5 HIGH 14 SPEED 1 ACCEL 1 CAPACITY 5 PARK 2\n", "hung twice"},
		{"load arity", rigHead + "LOAD LX1 280 lx-bar\n", "LOAD needs a hoist"},
		{"load unknown", rigHead + "LOAD ZZ 280 AS bar\n", "not a hoist this show hangs"},
		{"load negative", rigHead + "LOAD LX1 -5 AS bar\n", "is not a load"},
		{"park arity", rigHead + "PARK LX1\n", "PARK needs a hoist"},
		{"zone arity", rigHead + "ZONE midstage LX1\n", "at least two hoists"},
		{"zone unknown", rigHead + "ZONE midstage LX1 ZZ\n", "not a hoist this show hangs"},
		{"zone twice", rigHead + "ZONE midstage LX1 LX1\n", "names LX1 twice"},
		{"cue arity", rigHead + "CUE 10 AFTER\n", "CUE needs a label"},
		{"cue after keyword", rigHead + "CUE 10\nMOVE LX1 TO 6 IN 8\nCUE 20 WITH 2.0\n", "expects AFTER"},
		{"cue first after", rigHead + "CUE 10 AFTER 2.0\n", "nothing to follow"},
		{"cue negative delay", rigHead + "CUE 10\nMOVE LX1 TO 6 IN 8\nCUE 20 AFTER -1\n", "cannot follow"},
		{"cue trigger word", rigHead + "CUE 10\nMOVE LX1 TO 6 IN 8\nCUE 20 WHEN 10 AFTER 1\n", "expects ONCUE or ONEND"},
		{"cue unknown ref", rigHead + "CUE 10\nMOVE LX1 TO 6 IN 8\nCUE 20 ONEND 99 AFTER 1\n", "not in the stack yet"},
		{"move arity", rigHead + "CUE 10\nMOVE LX1 6.0 IN 8.0\n", "MOVE needs a hoist"},
		{"move keyword", rigHead + "CUE 10\nMOVE LX1 TO 6.0 OVER 8.0\n", "expects IN or AT"},
		{"move before cue", rigHead + "MOVE LX1 TO 6.0 IN 8.0\n", "comes before any cue"},
		{"move unknown", rigHead + "CUE 10\nMOVE ZZ TO 6.0 IN 8.0\n", "not a hoist this show hangs"},
		{"move no time", rigHead + "CUE 10\nMOVE LX1 TO 6.0 IN 0\n", "no time to happen"},
		{"move no speed", rigHead + "CUE 10\nMOVE LX1 TO 6.0 AT 0\n", "never arrives"},
		{"move twice", rigHead + "CUE 10\nMOVE LX1 TO 6.0 IN 8.0\nMOVE LX1 TO 2.0 IN 8.0\n", "moves LX1 twice"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse("x", tc.text)
			if err == nil {
				t.Fatalf("%s should not parse", tc.name)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s gave %q, want something about %q", tc.name, err, tc.want)
			}
			if !strings.HasPrefix(err.Error(), "line ") {
				t.Fatalf("%s gave %q, which does not say which line", tc.name, err)
			}
		})
	}
}

func TestEmptyShows(t *testing.T) {
	if _, err := Parse("x", "# nothing at all\n"); err == nil {
		t.Fatal("a show that hangs nothing should not parse")
	}
	_, err := Parse("x", rigHead)
	if err == nil || !strings.Contains(err.Error(), "no cues") {
		t.Fatalf("a show with no cues gave %v", err)
	}
	_, err = Parse("x", rigHead+"CUE 10\nCUE 20\nMOVE LX1 TO 6 IN 8\n")
	if err == nil || !strings.Contains(err.Error(), "cue 10 moves nothing") {
		t.Fatalf("an empty cue gave %v", err)
	}
}

func TestErrorReportsItsLine(t *testing.T) {
	_, err := Parse("x", rigHead+"CUE 10\nMOVE LX1 TO 6 IN 8\nFLY LX1\n")
	if err == nil {
		t.Fatal("FLY is not a command")
	}
	typed, ok := err.(*Error)
	if !ok {
		t.Fatalf("the error is a %T", err)
	}
	if typed.Line != 5 {
		t.Fatalf("the error is on line %d", typed.Line)
	}
	if !strings.Contains(typed.Error(), "line 5") {
		t.Fatalf("the error reads %q", typed)
	}
}
